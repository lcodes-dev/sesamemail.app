package models

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// PolicyKey names a platform-wide policy parameter stored in policy_parameters.
type PolicyKey string

const (
	PolicySendMaxRecipients           PolicyKey = "send.max_recipients"
	PolicySendMaxBytes                PolicyKey = "send.max_bytes"
	PolicySendPayloadTTLSeconds       PolicyKey = "send.payload_ttl_seconds"
	PolicySendMaxThrottleRetries      PolicyKey = "send.max_throttle_retries"
	PolicySendStaleClaimSeconds       PolicyKey = "send.stale_claim_seconds"
	PolicySendAccountRateFraction     PolicyKey = "send.account_rate_fraction"
	PolicyAWSControlPlaneRPS          PolicyKey = "aws.control_plane_rps"
	PolicyIdentitySESPollHours        PolicyKey = "identity.ses_poll_hours"
	PolicyIdentityVerifyDeadlineHours PolicyKey = "identity.verify_deadline_hours"
	PolicyAudienceUnengagedDays       PolicyKey = "audience.unengaged_days"
	PolicyAudienceUnengagedMinSends   PolicyKey = "audience.unengaged_min_sends"
	PolicyWarmupEnabled               PolicyKey = "warmup.enabled"
	PolicyWarmupPaces                 PolicyKey = "warmup.paces"
	PolicyPacingDelayRate             PolicyKey = "pacing.delay_rate"
	PolicyPacingPauseMinSent          PolicyKey = "pacing.pause_min_sent"
	PolicyPacingPauseBounceRate       PolicyKey = "pacing.pause_bounce_rate"
	PolicyPacingPauseComplaintRate    PolicyKey = "pacing.pause_complaint_rate"
	PolicyShowSpamVerdicts            PolicyKey = "deliverability.show_spam_verdicts"
	PolicyRecoveryProbePerDay         PolicyKey = "recovery.probe_per_day"
	PolicyRecoveryFirstShare          PolicyKey = "recovery.first_share"
	PolicyRecoveryMinPerDay           PolicyKey = "recovery.min_per_day"
	PolicyGuardrailEnabled            PolicyKey = "guardrail.enabled"
	PolicyGuardrailMinVolume          PolicyKey = "guardrail.min_volume"
	PolicyGuardrailBounceRatePause    PolicyKey = "guardrail.bounce_rate_pause"
	PolicyGuardrailComplaintRatePause PolicyKey = "guardrail.complaint_rate_pause"
	PolicyCampaignStopMinSent         PolicyKey = "campaign.stop_min_sent"
	PolicyCampaignStopBounceRate      PolicyKey = "campaign.stop_bounce_rate"
	PolicyCampaignStopComplaintRate   PolicyKey = "campaign.stop_complaint_rate"
	PolicyInboundKeepDays             PolicyKey = "inbound.keep_days"
	PolicyAutomationEntries           PolicyKey = "automations.entries_per_minute"
	PolicyEventsRetentionDays         PolicyKey = "events.retention_days"
)

// PolicyParameter is a platform-wide setting an operator can tune without a deploy.
type PolicyParameter struct {
	ID          string                   `json:"key" db:"key"`
	Value       db.JSON[json.RawMessage] `json:"value"`
	Description string                   `json:"description"`
	UpdatedAt   *time.Time               `json:"updated_at"`
}

var storedParameter = laravel.OnceFor(func(ctx context.Context, key PolicyKey) (json.RawMessage, error) {
	parameter, err := model.Find[PolicyParameter](ctx, string(key))
	if db.IsNotFound(err) {
		return nil, fmt.Errorf("unknown policy parameter %s", key)
	}

	return parameter.Value.V, err
})

// Policy reads a policy parameter as T.
func Policy[T any](ctx context.Context, key PolicyKey) (T, error) {
	var value T

	raw, err := storedParameter(ctx, key)
	if err != nil {
		return value, err
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("policy parameter %s: %w", key, err)
	}

	return value, nil
}
