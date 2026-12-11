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
	"sync"
	"time"

	"go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"

	"app/actions"
	"app/aws"
	"app/aws/iam"
	"app/models"
	"app/services"
)

// Topic names the topic customers' stacks report to, and the queue Sesame reads it from, in Sesame's own account.
// There's one of each in every offered region, because a stack can only report to a topic in its own region.
const Topic = "sesame-onboarding"

const (
	expired = "This link has expired. Start again from Sesame."
	wait    = 10 * time.Second
	batch   = 10
	// propagationGrace is how long a new role may fail to assume before the stack is failed: IAM takes a while to
	// make a new role usable everywhere.
	propagationGrace = 2 * time.Minute
)

// errNotAssumableYet leaves a stack's request in the queue, to try the role again when SQS redelivers it.
var errNotAssumableYet = errors.New("the role can't be assumed yet")

// Onboarding is only offered once the template is published (AWS_TEMPLATE_BUCKET) and the server has AWS
// credentials of its own for customers' roles to trust.
type Onboarding struct {
	Regions     []string
	Principal   string
	TemplateURL string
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
		Regions:     sesame.OfferedRegions(),
		Principal:   iam.PrincipalARN(caller.ARN),
		TemplateURL: bucketURL + "/" + iam.TemplateName(),
		account:     caller.AccountID,
	}, nil
}

// TopicARN is the topic stacks in the region report to.
func (o *Onboarding) TopicARN(region string) string {
	return fmt.Sprintf("arn:%s:sns:%s:%s:%s", iam.Partition(o.Principal), region, o.account, Topic)
}

// QueueURL is the queue Sesame reads the region's topic from.
func (o *Onboarding) QueueURL(region string) string {
	return fmt.Sprintf("https://sqs.%s.amazonaws.com/%s/%s", region, o.account, Topic)
}

// Offers reports whether stacks can launch in the region.
func (o *Onboarding) Offers(region string) bool {
	return slices.Contains(o.Regions, region)
}

// LaunchURL is the console's prefilled "Create stack" page, in the region the customer sends from.
func (o *Onboarding) LaunchURL(region, stackName, externalID string) string {
	query := url.Values{
		"templateURL":           {o.TemplateURL},
		"stackName":             {stackName},
		"param_SesamePrincipal": {o.Principal},
		"param_ExternalId":      {externalID},
		"param_CallbackTopic":   {o.TopicARN(region)},
	}

	return console(region) + "#/stacks/create/review?" + query.Encode()
}

// UpdatePermissionsURL is where to give a role made from an older template the permissions newer features need,
// or "" when it doesn't need them.
func (o *Onboarding) UpdatePermissionsURL(connection *models.AwsConnection) string {
	if connection.StackID == nil || !connection.PermissionsOutdated() {
		return ""
	}

	return o.UpdateURL(*connection.StackID)
}

// UpdateURL is the console's "Update stack" page with the current template, for roles made from an older one.
func (o *Onboarding) UpdateURL(stackID string) string {
	query := url.Values{"stackId": {stackID}, "templateURL": {o.TemplateURL}}

	return console(stackRegion(stackID)) + "#/stacks/update/template?" + query.Encode()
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

// Poll is the onboarding.ingest tick: it answers the custom-resource requests customers' stacks post.
func Poll(ctx context.Context) error {
	onboarding, err := OfServer(ctx)
	if onboarding == nil || err != nil {
		return err
	}

	_, err = cache.Lock("onboarding:ingest", time.Minute).Run(ctx, func(ctx context.Context) error {
		return onboarding.poll(ctx)
	})

	return err
}

func (o *Onboarding) poll(ctx context.Context) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	errs := make([]error, len(o.Regions))
	var wg sync.WaitGroup
	for i, region := range o.Regions {
		wg.Go(func() { errs[i] = o.pollRegion(ctx, driver, region) })
	}
	wg.Wait()

	return errors.Join(errs...)
}

func (o *Onboarding) pollRegion(ctx context.Context, driver aws.Driver, region string) error {
	target, queueURL := aws.Workload(region), o.QueueURL(region)
	messages, err := driver.Receive(ctx, target, queueURL, batch, wait)
	if err != nil {
		return err
	}

	// Each message is handled and deleted on its own, so one that fails or waits never holds up the others.
	for _, message := range messages {
		request, ok := requestFrom(message)
		if ok {
			err := answer(ctx, driver, message.MessageID, request)
			if errors.Is(err, errNotAssumableYet) {
				continue
			} else if err != nil {
				laravel.Report(ctx, fmt.Errorf("answer stack request %s from %s: %w", message.MessageID, region, err))
				continue
			}
		}
		if err := driver.Delete(ctx, target, queueURL, []string{message.ReceiptHandle}); err != nil {
			return err
		}
	}

	return nil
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

// requestFrom reads a request from its SNS envelope. Anyone may publish to the topic, so a request whose
// answer would go anywhere but AWS is dropped.
func requestFrom(message aws.QueueMessage) (stackRequest, bool) {
	var envelope struct {
		Message string `json:"Message"`
	}
	var request stackRequest
	if json.Unmarshal([]byte(message.Body), &envelope) != nil || json.Unmarshal([]byte(envelope.Message), &request) != nil {
		return request, false
	}

	rest, ok := strings.CutPrefix(request.ResponseURL, "https://")
	host, _, _ := strings.Cut(rest, "/")
	host, _, _ = strings.Cut(host, "?")
	host, _, _ = strings.Cut(host, "#")
	plain := strings.IndexFunc(host, func(char rune) bool {
		return !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '.' || char == '-')
	}) < 0

	return request, ok && plain && strings.HasSuffix(host, ".amazonaws.com")
}

func answer(ctx context.Context, driver aws.Driver, messageID string, request stackRequest) error {
	var reason string
	var err error
	switch request.RequestType {
	case "Create", "Update":
		reason, err = connect(ctx, driver, messageID, request)
	case "Delete":
		err = forget(ctx, request)
	}
	if err != nil {
		return err
	}

	return respond(ctx, request, reason)
}

// connect takes the role the stack made as the connection's credentials, once Sesame can actually assume it.
// It returns why the stack should fail, or "".
func connect(ctx context.Context, driver aws.Driver, messageID string, request stackRequest) (string, error) {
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

// forget fails the connection: deleting the stack deletes the role, so the connection can no longer work.
func forget(ctx context.Context, request stackRequest) error {
	connection, err := models.ConnectionByExternalID(ctx, request.Properties.ExternalID)
	if connection == nil || err != nil || connection.RoleARN == nil || *connection.RoleARN != request.PhysicalResourceID {
		return err
	}

	return model.Update(ctx, connection, db.Values{
		"status":     models.ConnectionFailed,
		"last_error": "the Sesame role was deleted in AWS",
	})
}

// respond answers CloudFormation at a presigned S3 URL, which is signed without a content type.
func respond(ctx context.Context, request stackRequest, reason string) error {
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
