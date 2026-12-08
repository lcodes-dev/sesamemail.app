// Package onboarding connects an AWS account in one click, through CloudFormation quick-create: the customer's
// stack creates the role and reports it back to Sesame's onboarding topic.
package onboarding

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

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
const Topic = "sesame-onboarding"

const (
	expired = "This link has expired. Start again from Sesame."
	wait    = 10 * time.Second
	batch   = 10
)

// Onboarding is only offered once the template is published (AWS_TEMPLATE_BUCKET) and the server has AWS
// credentials of its own for customers' roles to trust.
type Onboarding struct {
	Region      string
	Principal   string
	TemplateURL string
	TopicARN    string
	QueueURL    string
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

	principal := iam.PrincipalARN(caller.ARN)
	region, account := sesame.AwsOnboardingRegion, caller.AccountID

	return &Onboarding{
		Region:      region,
		Principal:   principal,
		TemplateURL: bucketURL + "/" + iam.TemplateName(),
		TopicARN:    fmt.Sprintf("arn:%s:sns:%s:%s:%s", iam.Partition(principal), region, account, Topic),
		QueueURL:    fmt.Sprintf("https://sqs.%s.amazonaws.com/%s/%s", region, account, Topic),
	}, nil
}

// LaunchURL is the console's prefilled "Create stack" page.
func (o *Onboarding) LaunchURL(stackName, externalID string) string {
	query := url.Values{
		"templateURL":           {o.TemplateURL},
		"stackName":             {stackName},
		"param_SesamePrincipal": {o.Principal},
		"param_ExternalId":      {externalID},
		"param_CallbackTopic":   {o.TopicARN},
	}

	return o.console() + "#/stacks/create/review?" + query.Encode()
}

// UpdateURL is the console's "Update stack" page with the current template, for roles made from an older one.
func (o *Onboarding) UpdateURL(stackID string) string {
	query := url.Values{"stackId": {stackID}, "templateURL": {o.TemplateURL}}

	return o.console() + "#/stacks/update/template?" + query.Encode()
}

func (o *Onboarding) console() string {
	return fmt.Sprintf("https://%[1]s.console.aws.amazon.com/cloudformation/home?region=%[1]s", o.Region)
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
	target := aws.Workload(o.Region)
	messages, err := driver.Receive(ctx, target, o.QueueURL, batch, wait)
	if err != nil {
		return err
	}

	var handled []string
	for _, message := range messages {
		if request, ok := requestFrom(message); ok {
			if err := o.answer(ctx, driver, request); err != nil {
				return err
			}
		}
		handled = append(handled, message.ReceiptHandle)
	}
	if len(handled) == 0 {
		return nil
	}

	return driver.Delete(ctx, target, o.QueueURL, handled)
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

func (o *Onboarding) answer(ctx context.Context, driver aws.Driver, request stackRequest) error {
	var reason string
	var err error
	switch request.RequestType {
	case "Create", "Update":
		reason, err = o.connect(ctx, driver, request)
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
func (o *Onboarding) connect(ctx context.Context, driver aws.Driver, request stackRequest) (string, error) {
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

	if _, err := driver.CallerIdentity(ctx, connection.Target(o.Region)); err != nil {
		values := db.Values{"status": models.ConnectionFailed, "last_error": err.Error()}
		return "Sesame couldn't assume the role: " + err.Error(), model.Update(ctx, connection, values)
	}
	if !fresh {
		return "", nil
	}
	regions, err := connection.RegionNames(ctx)
	if err != nil {
		return "", err
	}

	return "", actions.ConnectAws(ctx, connection, regions)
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
