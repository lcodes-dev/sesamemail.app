import type { DashboardNeedsInput } from '@/lib/dashboardNeeds';

export type WorkspaceRole = 'owner' | 'member';

export interface SharedUser {
    id: string;
    name: string;
    email: string;
    platform_role: 'owner' | 'support' | null;
}

export interface SharedWorkspace {
    slug: string;
    name: string;
    home_region: string;
    role: WorkspaceRole;
    unverified_senders: number;
    unread_conversations: number;
    locked: Feature[];
}

export type Feature = 'marketing' | 'mailboxes';

export interface SharedProps {
    [key: string]: unknown;
    user: SharedUser | null;
    workspace: SharedWorkspace | null;
    workspaces: { slug: string; name: string }[];
    /** Where people outside reach the app, which may not be the address it is open at. */
    public_url: string;
    saas_enabled: boolean;
    newsletter: boolean;
    support_email: string;
    needs?: DashboardNeedsInput | null;
}

export interface Identity {
    id: string;
    name: string;
    kind: 'domain' | 'email';
    region: string;
    imported: boolean;
    receives_directly: boolean;
    status: 'pending' | 'verifying' | 'verified' | 'failed';
    dkim_status: string | null;
    mail_from_domain: string | null;
    mail_from_status: string | null;
    last_error: string | null;
    dns_provider: string | null;
    dns_setup_started_at: string | null;
    dns_found_at: string | null;
    next_check_at: string | null;
    verified_at: string | null;
    created_at: string;
}

export interface DnsRecord {
    id: string;
    record_type: 'CNAME' | 'MX' | 'TXT';
    purpose: string;
    host: string;
    value: string;
    priority: number | null;
    status: string;
}

export interface ReceivingDomain {
    id: string;
    name: string;
    status: Identity['status'];
    records: DnsRecord[];
}

export interface RegionHealth {
    id: string;
    account: string | null;
    readable: boolean;
    region: string;
    wiring_status: 'pending' | 'ready' | 'failed';
    last_event_at: string | null;
}

export interface ConnectionRegion {
    id: string;
    region: string;
    status: 'sandbox' | 'review' | 'production';
    wiring_status: 'pending' | 'ready' | 'failed';
    wiring_error: string | null;
    enforcement_status: string | null;
    max_24h: number;
    max_rate: number;
    sent_24h: number;
    pa_case_id: string | null;
    pa_use_case: string | null;
    pa_review_status: 'pending' | 'granted' | 'denied' | 'failed' | 'closed' | null;
    pa_requested_at: string | null;
    pa_contact: string | null;
    pa_reminded_at: string | null;
    receiving_status: 'pending' | 'ready' | 'failed' | null;
    receiving_error: string | null;
    last_event_at: string | null;
}

export interface RegionProbe {
    region: string;
    available: boolean;
    production_access: boolean;
    sending_enabled: boolean;
    max_24h: number;
    max_rate: number;
    identities_count: number;
    verified_count: number;
    error?: string | null;
}

export interface AwsConnection {
    id: string;
    credential_mode: 'workload' | 'static' | 'assume_role';
    role_arn: string | null;
    access_key_id: string | null;
    account_id: string | null;
    status: 'pending' | 'ready' | 'degraded' | 'failed';
    last_error: string | null;
    last_verified_at: string | null;
    template_version: number | null;
    credentials_saved_at: string | null;
}

export interface ApiKey {
    id: string;
    name: string;
    public_id: string;
    hint: string;
    scopes: string[];
    last_used_at: string | null;
    expires_at: string | null;
    revoked_at: string | null;
    created_at: string;
}

export interface ApiKeySummary extends ApiKey {
    requests_30d: number;
    errors_30d: number;
}

export interface ApiKeyFailure {
    id: string;
    api_key_id: string;
    key_name: string;
    method: string;
    path: string;
    status: number;
    error_code: string | null;
    error_message: string | null;
    duration_ms: number;
    created_at: string;
}

export interface SendCredential {
    id: string;
    name: string;
    region: string;
    access_key_id: string;
    created_at: string;
}

export interface CreatedSendCredential {
    id: string;
    name: string;
    region: string;
    configuration_set: string | null;
    from_address: string;
    smtp_host: string;
    access_key_id: string;
    secret_access_key: string;
    smtp_password: string;
}

export interface FilterCondition {
    field: string;
    op: string;
    value?: string | number | string[];
}

export interface AudienceFilter {
    match: 'all' | 'any';
    conditions: FilterCondition[];
}

export interface FilterOptions {
    attributes: string[];
    events: string[];
    campaigns: { id: string; name: string }[];
    lists: { id: string; name: string }[];
    providers: string[];
}

export interface Segment {
    id: string;
    list_id: string;
    name: string;
    filter: AudienceFilter;
    count: number | null;
    counted_at: string | null;
}

export interface LinkTags {
    mode: 'missing' | 'overwrite' | 'off';
    source: string;
    medium: string;
    campaign: string;
    positions: boolean;
    everywhere: boolean;
}

export interface LinkResult {
    url: string;
    text: string;
    image: boolean;
    verdict: 'ok' | 'warning' | 'broken' | 'unsure';
    reason: string;
    chain: string[];
}

export interface LinkCheck {
    broken: number;
    warnings: number;
    results: LinkResult[];
    notes: string[];
    checked_at: string | null;
    started_at: string | null;
}

export interface WebhookEndpoint {
    id: string;
    url: string;
    event_types: string[];
    enabled: boolean;
    disabled_reason: string | null;
    failing_since: string | null;
    previous_secret_expires_at: string | null;
    created_at: string;
}

export interface WebhookDelivery {
    id: string;
    event_type: string;
    payload: unknown;
    status: 'pending' | 'delivered' | 'failed';
    attempts: number;
    next_attempt_at: string | null;
    status_code: number | null;
    error: string | null;
    response: string | null;
    created_at: string;
}

export interface SenderOption {
    kind: 'domain' | 'email';
    name: string;
    addresses: string[];
    verified: boolean;
}

export interface ContactList {
    id: string;
    name: string;
    description: string | null;
    double_opt_in: boolean;
    from_address: string | null;
    archive_slug: string | null;
    archive_enabled: boolean;
    archive_indexable: boolean;
    created_at: string;
}

export interface SignupSettings {
    title: string;
    description: string;
    ask_name: boolean;
    fields: { key: string; label: string }[];
    consent: string;
    success: string;
}

export interface SignupForm {
    id: string;
    enabled: boolean;
    settings: SignupSettings;
    allowed_origins: string[];
}

export type FeedMode = 'each' | 'daily' | 'weekly';

export interface Feed {
    id: string;
    url: string;
    title: string;
    mode: FeedMode;
    weekday: number;
    hour: number;
    time_zone: string;
    from_address: string;
    segment_id: string | null;
    auto_send: boolean;
    next_at: string;
    problem: string | null;
}

/** A sign-up form as visitors see it. */
export interface PublicForm {
    id: string;
    settings: SignupSettings;
    confirms: boolean;
}

export type MemberStatus = 'pending' | 'subscribed' | 'unsubscribed';

export interface ContactImport {
    id: string;
    filename: string;
    attested: boolean;
    status: 'queued' | 'running' | 'done' | 'failed';
    total: number;
    imported: number;
    updated: number;
    invalid: number;
    duplicates: number;
    suppressed: number;
    flagged: number;
    flagged_examples: string[] | null;
    error: string | null;
    finished_at: string | null;
}

export interface MemberCounts {
    list_id: string;
    subscribed: number;
    pending: number;
    unsubscribed: number;
}

export interface Contact {
    id: string;
    email: string;
    name: string | null;
    attributes: Record<string, unknown>;
    status: 'active' | 'bounced' | 'complained';
    created_at: string;
}

export type TemplateKind = 'marketing' | 'transactional';
export type TemplateFormat = 'html' | 'markdown';

export interface LintIssue {
    level: 'error' | 'warning';
    message: string;
}

export interface Template {
    id: string;
    name: string;
    slug: string;
    kind: TemplateKind;
    format: TemplateFormat;
    draft_version_id: string | null;
    approved_version_id: string | null;
}

export interface TemplateVersion {
    id: string;
    template_id: string;
    number: number;
    subject: string;
    html: string;
    text: string | null;
    markdown: string | null;
    source: 'ui' | 'mcp';
    note: string | null;
    lint: LintIssue[];
    created_at: string;
    author?: { name: string } | null;
    token?: { name: string; oauth_client: { name: string } | null } | null;
}

export type CampaignStatus = 'draft' | 'scheduled' | 'sending' | 'paused' | 'completed' | 'cancelled';

export interface Campaign {
    id: string;
    name: string;
    status: CampaignStatus;
    list_id: string | null;
    template_version_id: string | null;
    from_address: string;
    region: string | null;
    subject_override: string | null;
    reply_inbox_id: string | null;
    scheduled_at: string | null;
    rate: number;
    total: number;
    sent: number;
    failed: number;
    uncertain: number;
    started_at: string | null;
    completed_at: string | null;
    pause_reason: string | null;
    hold_reason: string | null;
    skip_unengaged: boolean;
    segment_id: string | null;
    audience_filter: AudienceFilter | null;
    subject_test: CampaignSubjectTest | null;
    link_tags: LinkTags | null;
    pace: PaceName | null;
    published_at: string | null;
    feed_id: string | null;
    test_ends_at: string | null;
    winner_variant_id: string | null;
    created_at: string;
}

export type PaceName = 'conservative' | 'moderate' | 'aggressive' | 'custom';

export interface Pace {
    start: number;
    growth: number;
    every: number;
    max: number;
    /** The providers that start with another number than `start`. */
    starts?: Record<string, number>;
}

export type Paces = Record<'conservative' | 'moderate' | 'aggressive', Pace>;

export interface ChosenPace {
    name: PaceName;
    custom: Pace | null;
    for_sender: boolean;
}

export interface Reached {
    provider: string;
    people: number;
    first_day: number;
    /** The UTC day the last of them get it, or null when that's too far away to tell. */
    done_by: string | null;
}

export interface Estimate {
    finishes_at: string | null;
    days: number;
    /** The providers it goes to, those with the most people first. */
    reached: Reached[];
}

export interface SubjectTest {
    subjects: string[];
    hours: number;
    by: 'opens' | 'clicks';
}

export interface CampaignSubjectTest {
    share: number;
    hours: number;
    by: 'opens' | 'clicks';
}

export interface VariantResult {
    id: string;
    position: number;
    subject: string;
    sent: number;
    waiting: number;
    opened: number;
    clicked: number;
}

export interface ApprovedEmail {
    version_id: string;
    template_id: string;
    template: string;
    number: number;
    subject: string;
    approved_at: string | null;
}

export interface WorkspaceTraffic {
    slug: string;
    name: string;
    sending_status: 'active' | 'paused';
    status_note: string | null;
    home_region: string;
    sent: number;
    bounced: number;
    complained: number;
    billing_status: SubscriptionStatus | null;
    created_at: string;
}

export type SubscriptionStatus =
    | 'active'
    | 'trialing'
    | 'past_due'
    | 'unpaid'
    | 'paused'
    | 'scheduled_cancel'
    | 'canceled'
    | 'expired'
    | 'disputed';

export type Plan = 'send' | 'send_inbox' | 'send_marketing' | 'engage';

export type BillingInterval = 'monthly' | 'yearly';

export interface Billing {
    subscription: {
        plan: Plan;
        interval: BillingInterval;
        status: SubscriptionStatus;
        creem_customer_id: string | null;
        current_period_end: string | null;
        past_due_since: string | null;
    } | null;
    trial: { ends_at: string; days_left: number; ended: boolean; extended: boolean } | null;
    subscribed: boolean;
    unfinished_checkout: boolean;
    /** Plans can't be bought yet, so every trial runs on until they can. */
    plans_soon: boolean;
    can_send: boolean;
    owner: string;
}

export type ConversationStatus = 'open' | 'waiting' | 'closed' | 'spam';
export type Priority = 'none' | 'low' | 'medium' | 'high' | 'urgent';
export type MessageKind = 'inbound' | 'outbound' | 'note';

export type InboxKind = 'shared' | 'support';

export interface Inbox {
    id: string;
    identity_id: string;
    name: string;
    local_part: string;
    forwarded: boolean;
    signature: string | null;
    auto_reply: boolean;
    auto_reply_text: string | null;
    kind: InboxKind;
    close_email: boolean;
    close_email_text: string | null;
    forward_code: string | null;
    forward_link: string | null;
    forward_set_up_at: string | null;
    forward_confirmed_at: string | null;
    last_email_at: string | null;
    created_at: string;
}

export interface Conversation {
    id: string;
    inbox_id: string;
    number: number;
    subject: string;
    status: ConversationStatus;
    priority: Priority;
    assignee_id: string | null;
    contact_id: string | null;
    campaign_id: string | null;
    customer_email: string;
    customer_name: string | null;
    preview: string;
    draft_preview?: string;
    draft_author?: string;
    last_from_us: boolean;
    unread: boolean;
    last_message_at: string;
    created_at: string;
    assignee?: { id: string; name: string } | null;
    campaign?: { id: string; name: string } | null;
}

export interface Attachment {
    filename: string;
    content_type: string;
    size: number;
    content_id?: string;
    inline?: boolean;
}

export interface ConversationMessage {
    id: string;
    conversation_id: string;
    kind: MessageKind;
    author_id: string | null;
    author_label: string | null;
    from_email: string;
    from_name: string | null;
    to_addresses: string[];
    cc_addresses: string[];
    subject: string;
    text: string;
    html: string | null;
    verdicts: { spf: boolean; dkim: boolean; dmarc: boolean; spam: boolean; virus: boolean };
    attachments: Attachment[];
    files_gone: boolean;
    created_at: string;
}

export type AutomationStatus = 'draft' | 'active' | 'paused';
export type AutomationKind = 'marketing' | 'account';
export type WaitUnit = 'minutes' | 'hours' | 'days';
export type StepType = 'send' | 'wait' | 'wait_for' | 'if' | 'update' | 'webhook' | 'exit';

export interface AutomationStep {
    id: string;
    type: StepType;
    name?: string;
    template_version_id?: string;
    subject?: string;
    amount?: number;
    unit?: WaitUnit;
    at?: string;
    weekdays?: boolean;
    event?: string;
    filter?: AudienceFilter;
    last_email?: 'open' | 'click';
    set?: Record<string, string>;
    unset?: string[];
    leave?: boolean;
    join_id?: string;
    endpoint_id?: string;
    yes?: AutomationStep[];
    no?: AutomationStep[];
}

export interface AutomationTrigger {
    type: 'event' | 'joined' | 'api';
    event?: string;
    where?: Record<string, string>;
}

export interface AutomationFlow {
    trigger: AutomationTrigger;
    entry: { rule: 'once' | 'again' | 'after_days'; days?: number };
    leave_on?: string;
    time_zone: string;
    steps: AutomationStep[];
}

export interface Automation {
    id: string;
    name: string;
    kind: AutomationKind;
    status: AutomationStatus;
    list_id: string | null;
    from_address: string;
    draft: AutomationFlow;
    version_id: string | null;
    problem: string | null;
}

/** Something to fix before it can start. Where is a step's ID, or "trigger", "steps" or "from". */
export interface AutomationToDo {
    where: string;
    text: string;
}

export interface AutomationRecipe {
    key: string;
    name: string;
    description: string;
    kind: AutomationKind;
    /** What the customer's app reports to start it, or "". */
    event: string;
}

export interface StepCount {
    step_id: string;
    waiting: number;
    sent: number;
    not_sent: number;
    yes: number;
    no: number;
    done: number;
    opened: number;
    clicked: number;
}

export interface Enrollment {
    id: string;
    status: 'running' | 'done' | 'left' | 'failed';
    reason: string | null;
    step_id: string | null;
    waiting_for: string | null;
    wake_at: string | null;
    started_at: string;
    finished_at: string | null;
    contact: { id: string; email: string; name: string | null };
    steps: {
        id: string;
        step_id: string;
        outcome: 'sent' | 'waited' | 'yes' | 'no' | 'done' | 'not_sent';
        detail: string | null;
        created_at: string;
    }[];
}
