// Package onboarding connects an AWS account in one click, through CloudFormation quick-create: the customer's
// stack creates the role and reports it back to Sesame's onboarding topic.
package onboarding

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/actions"
	"app/aws"
	"app/aws/iam"
	"app/models"
	"app/services"
)

const (
	expired = "This link has expired. Start again from Sesame."
	// propagationGrace is how long a new role may fail to assume before the stack is failed: IAM takes a while to
	// make a new role usable everywhere.
	propagationGrace = 2 * time.Minute
)

// errNotAssumableYet triggers a short delayed retry while IAM finishes propagating the new role.
var errNotAssumableYet = errors.New("the role can't be assumed yet")

// Onboarding is only offered once the template is published (AWS_TEMPLATE_BUCKET) and the server has AWS
// credentials of its own for customers' roles to trust. Because IAM roles are global, every quick-create stack
// launches in Region (AWS_REGION) and reports back to a single SNS topic there.
type Onboarding struct {
	Region      string
	Regions     []string
	Principal   string
	TemplateURL string
	Topic       string
	account     string
}

// OfServer is this server's onboarding, or nil when it doesn't offer one.
func OfServer(ctx context.Context) (*Onboarding, error) {
	sesame := services.From(ctx).Sesame
	bucketURL := sesame.TemplateBucketURL()
	if bucketURL == "" {
		return nil, nil
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}
	caller, err := driver.WorkloadIdentity(ctx)
	if caller == nil || err != nil {
		return nil, err
	}

	return &Onboarding{
		Region:      sesame.AwsRegion,
		Regions:     sesame.OfferedRegions(),
		Principal:   iam.PrincipalARN(caller.ARN),
		TemplateURL: bucketURL + "/" + iam.TemplateName(),
		Topic:       sesame.AwsOnboardingTopic,
		account:     caller.AccountID,
	}, nil
}

// PublishTemplate uploads the current CloudFormation template, which links open, to the template bucket. It does
// nothing when this server doesn't offer stack onboarding, and leaves the onboarding topic alone.
func PublishTemplate(ctx context.Context) error {
	setup, err := OfServer(ctx)
	if err != nil || setup == nil {
		return err
	}
	template := iam.CloudFormationTemplate(iam.Partition(setup.Principal), "", "", "", services.From(ctx).Sesame.TrackingDomains)

	return storage.Use("aws_templates").Put(ctx, iam.TemplateName(), []byte(template))
}

// TopicARN is the single onboarding topic in Region that customer stacks report to.
func (o *Onboarding) TopicARN() string {
	return fmt.Sprintf("arn:%s:sns:%s:%s:%s", iam.Partition(o.Principal), o.Region, o.account, o.Topic)
}

// OwnsTopic reports whether topicARN is this server's onboarding callback topic.
func (o *Onboarding) OwnsTopic(topicARN string) bool {
	return o.TopicARN() == topicARN
}

// Offers reports whether a workspace may send from region.
func (o *Onboarding) Offers(region string) bool {
	return slices.Contains(o.Regions, region)
}

// LaunchURL is the console's prefilled "Create stack" page in Region (IAM roles are global, so one stack region
// serves every SES sending region).
func (o *Onboarding) LaunchURL(stackName, externalID string) string {
	query := url.Values{
		"templateURL":           {o.TemplateURL},
		"stackName":             {stackName},
		"param_SesamePrincipal": {o.Principal},
		"param_ExternalId":      {externalID},
		"param_CallbackTopic":   {o.TopicARN()},
	}

	return console(o.Region) + "#/stacks/create/review?" + query.Encode()
}

// UpdatePermissionsURL is where to give a role made from an older template the permissions newer features need,
// or nil when it doesn't need them or this server doesn't offer stack onboarding.
func UpdatePermissionsURL(ctx context.Context, connection *models.AwsConnection) (*string, error) {
	if connection == nil || !connection.PermissionsOutdated() {
		return nil, nil
	}

	return StackUpdateURL(ctx, connection)
}

// StackUpdateURL is where to give the role what this server's template asks for now, or nil when it wasn't made there.
func StackUpdateURL(ctx context.Context, connection *models.AwsConnection) (*string, error) {
	if connection == nil || connection.StackID == nil {
		return nil, nil
	}
	setup, err := OfServer(ctx)
	if err != nil || setup == nil {
		return nil, err
	}
	query := url.Values{"stackId": {*connection.StackID}, "templateURL": {setup.TemplateURL}}
	link := console(stackRegion(*connection.StackID)) + "#/stacks/update/template?" + query.Encode()

	return &link, nil
}

func console(region string) string {
	return fmt.Sprintf("https://%[1]s.console.aws.amazon.com/cloudformation/home?region=%[1]s", region)
}

// stackRegion reads the region from a stack ID: arn:aws:cloudformation:<region>:<account>:stack/<name>/<id>.
func stackRegion(stackID string) string {
	if parts := strings.Split(stackID, ":"); len(parts) > 3 {
		return parts[3]
	}

	return ""
}

const retryDelay = 15 * time.Second

// HandleNotification handles one CloudFormation custom-resource callback delivered via SNS HTTPS webhook.
// If the new IAM role isn't assumable yet, it schedules a short delayed retry job while within propagationGrace.
func HandleNotification(ctx context.Context, message aws.SNSMessage) error {
	request, ok := requestFrom(message)
	if !ok {
		return nil
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	err = handleStackRequest(ctx, driver, message.MessageID, request)
	if errors.Is(err, errNotAssumableYet) {
		_, err = queue.Delay(retryDelay).Dispatch(ctx, RetryCallback{Message: message})
	}

	return err
}

// RetryCallback retries a CloudFormation onboarding callback after IAM role propagation.
type RetryCallback struct {
	Message aws.SNSMessage `json:"message"`
}

func (RetryCallback) JobName() string { return "onboarding.retry_callback" }

func (RetryCallback) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{10 * time.Second}, Timeout: time.Minute}
}

func (j RetryCallback) Handle(ctx context.Context) error {
	return HandleNotification(ctx, j.Message)
}

type stackRequest struct {
	RequestType        string          `json:"RequestType"`
	ResponseURL        string          `json:"ResponseURL"`
	StackID            string          `json:"StackId"`
	RequestID          string          `json:"RequestId"`
	LogicalResourceID  string          `json:"LogicalResourceId"`
	PhysicalResourceID string          `json:"PhysicalResourceId"`
	Properties         stackConnection `json:"ResourceProperties"`
}

type stackConnection struct {
	RoleARN         string `json:"RoleArn"`
	ExternalID      string `json:"ExternalId"`
	TemplateVersion string `json:"TemplateVersion"`
}

// requestFrom reads a request from its SNS notification. Anyone may publish to the topic, so a request whose
// answer would go anywhere but AWS is dropped.
func requestFrom(envelope aws.SNSMessage) (stackRequest, bool) {
	var request stackRequest
	if json.Unmarshal([]byte(envelope.Message), &request) != nil {
		return request, false
	}

	parsed, err := url.Parse(request.ResponseURL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" {
		return request, false
	}
	host := parsed.Hostname()

	return request, strings.HasSuffix(host, ".amazonaws.com") && !strings.HasPrefix(host, ".")
}

func handleStackRequest(ctx context.Context, driver aws.Driver, messageID string, request stackRequest) error {
	var reason string
	var err error
	switch request.RequestType {
	case "Create", "Update":
		reason, err = connectStackRole(ctx, driver, messageID, request)
	case "Delete":
		err = failConnectionForDeletedRole(ctx, request)
	}
	if err != nil {
		return err
	}

	return respondToCloudFormation(ctx, request, reason)
}

// connectStackRole takes the role the stack made as the connection's credentials, once Sesame can actually assume it.
// It returns why the stack should fail, or "".
func connectStackRole(ctx context.Context, driver aws.Driver, messageID string, request stackRequest) (string, error) {
	stack := request.Properties
	connection, err := models.ConnectionByExternalID(ctx, stack.ExternalID)
	if connection == nil || err != nil {
		return expired, err
	}

	fresh := connection.RoleARN == nil || *connection.RoleARN != stack.RoleARN || connection.Status == models.ConnectionFailed
	values := db.Values{"stack_id": request.StackID, "template_version": nil}
	if version, err := strconv.Atoi(stack.TemplateVersion); err == nil {
		values["template_version"] = version
	}
	if fresh {
		values["credential_mode"] = models.AssumeRole
		values["role_arn"] = stack.RoleARN
		values["credential_version"] = connection.CredentialVersion + 1
		values["credentials_saved_at"] = date.Now(ctx)
		values["status"] = models.ConnectionPending
		values["last_error"] = nil
	}
	if err := model.Update(ctx, connection, values); err != nil {
		return "", err
	}

	if _, err := driver.CallerIdentity(ctx, connection.Target(stackRegion(request.StackID))); err != nil {
		if waiting, waitErr := withinPropagationGrace(ctx, messageID); waiting || waitErr != nil {
			return "", cmp.Or(waitErr, errNotAssumableYet)
		}
		values := db.Values{"status": models.ConnectionFailed, "last_error": err.Error()}
		return "Sesame couldn't assume the role: " + err.Error(), model.Update(ctx, connection, values)
	}
	// A stack update may have granted the permissions receiving failed for.
	if err := actions.RetryReceiving(ctx, connection); err != nil {
		return "", err
	}
	if err := actions.FindDnsProviders(ctx, connection); err != nil {
		return "", err
	}
	// A pending connection hasn't been checked yet, which is also the case when an earlier delivery waited for the role.
	if !fresh && connection.Status != models.ConnectionPending {
		return "", nil
	}
	regions, err := connection.RegionNames(ctx)
	if err != nil {
		return "", err
	}

	return "", actions.ConnectAws(ctx, connection, regions)
}

// withinPropagationGrace reports whether the request first arrived less than propagationGrace ago.
func withinPropagationGrace(ctx context.Context, messageID string) (bool, error) {
	key := "onboarding:first-seen:" + messageID
	now := date.Now(ctx)
	if _, err := cache.Add(ctx, key, now, 2*propagationGrace); err != nil {
		return false, err
	}
	firstSeen, _, err := cache.Get[time.Time](ctx, key)

	return now.Sub(firstSeen) < propagationGrace, err
}

// failConnectionForDeletedRole fails the connection: deleting the stack deletes the role, so the connection can no longer work.
func failConnectionForDeletedRole(ctx context.Context, request stackRequest) error {
	connection, err := models.ConnectionByExternalID(ctx, request.Properties.ExternalID)
	if connection == nil || err != nil || connection.RoleARN == nil || *connection.RoleARN != request.PhysicalResourceID {
		return err
	}

	return model.Update(ctx, connection, db.Values{
		"status":     models.ConnectionFailed,
		"last_error": "the Sesame role was deleted in AWS",
	})
}

// respondToCloudFormation answers CloudFormation at a presigned S3 URL, which is signed without a content type.
func respondToCloudFormation(ctx context.Context, request stackRequest, reason string) error {
	status, physicalResourceID := "SUCCESS", request.Properties.RoleARN
	if reason != "" {
		status = "FAILED"
	}
	if request.RequestType == "Delete" {
		physicalResourceID = request.PhysicalResourceID
	}
	body, err := json.Marshal(map[string]string{
		"Status":             status,
		"Reason":             reason,
		"PhysicalResourceId": physicalResourceID,
		"StackId":            request.StackID,
		"RequestId":          request.RequestID,
		"LogicalResourceId":  request.LogicalResourceID,
	})
	if err != nil {
		return err
	}

	_, err = httpclient.Body(body, "").EnsureSuccessful().Put(ctx, request.ResponseURL)

	return err
}
