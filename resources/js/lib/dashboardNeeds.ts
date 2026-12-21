import type { Need, Tone } from '@/components/Needs';
import { number } from '@/lib/format';
import type { AwsConnection, Billing, ConnectionRegion, Identity, SharedWorkspace } from '@/types';

export interface DashboardRegion {
    region: string;
    status: ConnectionRegion['wiring_status'];
    access: ConnectionRegion['status'];
    max_24h: number;
    max_rate: number;
    sent_24h: number;
    error: string | null;
}

export interface DashboardInboxSummary {
    id: string;
    name: string;
    receiving: boolean;
    open: number;
    unassigned: number;
    urgent: number;
    oldest_waiting: string | null;
}

export interface DashboardNeedsInput {
    connection: AwsConnection | null;
    inboxes: DashboardInboxSummary[];
    regions: DashboardRegion[];
    problems: string[];
    identities: Identity[];
    ai_drafts: { id: string; name: string; app: string | null; issues: number }[];
    first_run: boolean;
    has_templates: boolean;
    has_keys: boolean;
    billing: Billing | null;
    paused: string | null;
    can_resume: boolean;
    permissions_outdated: boolean;
    update_permissions_url: string | null;
}

const severity: Record<Tone, number> = { bad: 0, warn: 1, info: 2, ok: 3 };

export function needsOf(workspace: SharedWorkspace & { base: string }, props: DashboardNeedsInput): Need[] {
    const { connection, regions, problems, identities, ai_drafts, first_run, has_templates, has_keys, billing } = props;
    const { paused, can_resume } = props;
    const { base } = workspace;
    const managesConnection = workspace.role === 'owner';
    const log =
        connection && managesConnection
            ? { label: 'View progress', href: `${base}/aws-connections/${connection.id}` }
            : undefined;
    const needs: Need[] = [];
    const late = billing?.subscription?.past_due_since;

    if (paused !== null) {
        needs.push({
            tone: 'bad',
            title: 'Sending is paused',
            detail: paused || 'Sesame paused this workspace. Nothing is sent until it’s resumed.',
            action: can_resume
                ? { label: 'Resume sending', href: `${base}/sending-pause`, method: 'delete' }
                : undefined,
        });
    }

    if (billing && (!billing.can_send || late)) {
        needs.push({
            tone: 'bad',
            title: 'Billing needs attention',
            detail: billing.can_send
                ? 'A payment failed. Update the card in Creem before Creem cancels the plan.'
                : billing.trial?.ended
                  ? 'The trial ended. Sending is paused until the owner chooses a plan.'
                  : 'Sending is stopped until this workspace has an active subscription.',
            action: { label: 'Open billing', href: `${base}/settings` },
        });
    }

    if (!connection) {
        needs.push({
            tone: 'warn',
            title: 'Connect your AWS account',
            detail: 'Sesame sends through SES in your own AWS account.',
            action: { label: 'Start', href: `${base}/aws-connections/create` },
        });
    } else if (connection.status === 'failed') {
        needs.push({
            tone: 'bad',
            title: 'Sesame couldn’t verify your AWS access',
            detail: connection.last_error ?? 'Check the role or keys and try again.',
            action: { label: 'Try again', href: `${base}/aws-connections/create` },
        });
    } else if (problems.length > 0) {
        needs.push({
            tone: 'bad',
            title: 'Some regions couldn’t be set up',
            detail: problems.join(' · '),
            action: log,
        });
    } else if (regions.length === 0 || regions.some((region) => region.status === 'pending')) {
        needs.push({
            tone: 'info',
            title: 'Setting up SES in your account',
            detail: 'Creating event delivery and configuration sets in each region.',
            action: log,
        });
    }

    if (connection && props.permissions_outdated) {
        const url = props.update_permissions_url;
        needs.push({
            tone: 'warn',
            title: 'Update your AWS permissions',
            detail: url
                ? 'This version of Sesame needs a few more permissions in your AWS account. It takes a minute in CloudFormation.'
                : 'This version of Sesame needs a few more permissions in your AWS account. Ask an owner to update them.',
            action: url ? { label: 'Update permissions ↗', href: url, external: true, primary: true } : undefined,
        });
    }

    for (const identity of identities.filter((identity) => identity.status !== 'verified')) {
        const action = { label: 'Open', href: `${base}/identities/${identity.id}` };

        if (identity.status === 'failed') {
            needs.push({
                tone: 'bad',
                title: `${identity.name} couldn’t be verified`,
                detail: identity.last_error ?? 'Check it and try again.',
                action,
            });
        } else if (identity.kind === 'domain' && identity.dns_found_at) {
            needs.push({
                tone: 'info',
                title: `${identity.name}’s records are in place`,
                detail: 'Waiting for AWS to confirm them. That usually takes minutes, now and then a few hours.',
                action: {
                    label: 'Check DNS now',
                    href: `${base}/identities/${identity.id}/dns-checks`,
                    method: 'post',
                },
            });
        } else if (identity.kind === 'domain') {
            needs.push({
                tone: 'warn',
                title: `${identity.name} is waiting for its DNS records`,
                detail: 'Sesame checks on its own, and AWS keeps trying for up to 72 hours.',
                action: {
                    label: 'Check DNS now',
                    href: `${base}/identities/${identity.id}/dns-checks`,
                    method: 'post',
                    primary: true,
                },
            });
        } else {
            needs.push({
                tone: 'warn',
                title: `Click the link sent to ${identity.name}`,
                detail: 'AWS emailed a verification link. It expires after 24 hours.',
                action,
            });
        }
    }

    for (const region of regions) {
        if (region.status !== 'ready') {
            continue;
        }
        if (region.access === 'sandbox') {
            needs.push({
                tone: 'warn',
                title: `${region.region} is still in the sandbox`,
                detail: `${number(region.max_24h)} emails a day, to verified recipients only. AWS reviews requests, usually within a day.`,
                action: {
                    label: 'Request production access',
                    href: `${base}/settings/aws?production=${region.region}`,
                },
            });
        } else if (region.access === 'review') {
            needs.push({
                tone: 'info',
                title: `${region.region} production access is under review`,
                detail: 'AWS usually answers within a day.',
                action: { label: 'View', href: `${base}/settings/aws` },
            });
        }
    }

    if (!workspace.locked.includes('mailboxes')) {
        for (const inbox of props.inboxes.filter((inbox) => !inbox.receiving)) {
            needs.push({
                tone: 'warn',
                icon: 'inbox',
                title: `${inbox.name} hasn’t received any email yet`,
                detail: 'Check it’s forwarded or its DNS record is in place, then send a test.',
                action: { label: 'Finish setup', href: `${base}/inboxes/${inbox.id}` },
            });
        }
    }

    for (const draft of ai_drafts) {
        needs.push({
            tone: 'info',
            title: `${draft.name} has a new draft from ${draft.app ?? 'an AI app'}`,
            detail: draft.issues
                ? `${draft.issues} warning${draft.issues > 1 ? 's' : ''} to fix before approval`
                : 'Ready for you to approve',
            action: { label: 'Review', href: `${base}/templates/${draft.id}` },
        });
    }

    if (first_run && regions.some((region) => region.status === 'ready')) {
        if (identities.length === 0) {
            needs.push({
                tone: 'warn',
                icon: 'senders',
                title: 'Add a domain to send from',
                detail: 'Verify it with three DNS records, then send as anyone@yourdomain',
                action: { label: 'Add domain', href: `${base}/identities?add=domain` },
            });
        }
        if (!has_templates) {
            needs.push({
                tone: 'info',
                icon: 'templates',
                title: 'Create your first template',
                detail: 'Write it once, fill in names and links when you send',
                action: { label: 'New template', href: `${base}/templates?new=1` },
            });
        }
        if (!has_keys) {
            needs.push({
                tone: 'info',
                icon: 'developers',
                title: 'Create an API key',
                detail: 'So your app can send through Sesame',
                action: { label: 'Create key', href: `${base}/developers?create=1` },
            });
        }
    }

    return needs.sort((a, b) => severity[a.tone] - severity[b.tone]);
}
