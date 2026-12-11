import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink, buttonClass } from '@/components/Button';
import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import EnableRegion from '@/components/EnableRegion';
import Icon from '@/components/Icon';
import Menu from '@/components/Menu';
import Meter from '@/components/Meter';
import RegionStatus from '@/components/RegionStatus';
import RequestProductionAccess, { type Draft } from '@/components/RequestProductionAccess';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { clock, dateTime, number, regionName } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { AwsConnection, ConnectionRegion } from '@/types';

interface SendingIdentity {
    id: string;
    name: string;
    kind: 'domain' | 'email';
    region: string;
    status: 'pending' | 'verifying' | 'verified' | 'failed';
}

interface Props {
    draft: Draft;
    identities: SendingIdentity[];
    connection: AwsConnection | null;
    external_id: string | null;
    update_permissions_url: string | null;
    regions: ConnectionRegion[];
    available: string[];
}

const modes = {
    assume_role: 'IAM role',
    static: 'Access keys',
    workload: "This server's credentials",
};

const wiring = {
    pending: { status: 'checking', label: 'Setting up' },
    ready: { status: 'active', label: 'Ready' },
    failed: { status: 'failed', label: 'Failed' },
} as const;

const connectionPills = {
    pending: { status: 'checking', label: 'Checking' },
    ready: { status: 'active', label: 'Connected' },
    degraded: { status: 'pending', label: 'Degraded' },
    failed: { status: 'failed', label: 'Failed' },
} as const;

export default function Aws({
    draft,
    identities,
    connection,
    external_id,
    update_permissions_url,
    regions,
    available,
}: Props) {
    const { base } = useWorkspace();
    const query = useQuery();
    const [enabling, setEnabling] = useState(query.get('enable') !== null && available.length > 0);
    const [requesting, setRequesting] = useState(
        regions.find((region) => region.region === query.get('production') && region.status === 'sandbox')?.region ??
            null,
    );

    if (!connection) {
        return (
            <AppLayout title="AWS connection">
                <Card
                    title="Connect your AWS account"
                    description="Sesame provisions SES in your own account: identities, DKIM, configuration sets and event delivery."
                    footer={<ButtonLink href={`${base}/aws-connections/create`}>Connect AWS</ButtonLink>}
                />
            </AppLayout>
        );
    }

    const retest = () => router.post(`${base}/aws-connections/${connection.id}/verifications`);
    const pill = connectionPills[connection.status];

    return (
        <AppLayout title="AWS connection">
            <PageHeader
                title="AWS connection"
                badge={<Pill status={pill.status}>{pill.label}</Pill>}
                description={
                    connection.last_verified_at
                        ? `Last verified ${dateTime(connection.last_verified_at)}`
                        : 'Not verified yet'
                }
                actions={
                    <>
                        <ButtonLink href={`${base}/aws-connections/create`} variant="secondary">
                            Change connection
                        </ButtonLink>
                        <Button onClick={retest}>Re-test connection</Button>
                    </>
                }
            />

            {update_permissions_url && (
                <div className="mb-4 flex items-center gap-3 rounded-lg bg-warn-bg px-3.5 py-3 text-[13px]">
                    <span>Sesame needs a few more AWS permissions for newer features.</span>
                    <a
                        href={update_permissions_url}
                        target="_blank"
                        rel="noopener"
                        className={`ml-auto ${buttonClass('secondary')}`}
                    >
                        Update permissions ↗
                    </a>
                </div>
            )}

            {connection.last_error && (
                <div className="mb-4 rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">
                    {connection.last_error}
                </div>
            )}

            <div className="flex flex-col gap-3">
                <Regions
                    regions={regions}
                    identities={identities}
                    canEnable={available.length > 0}
                    onEnable={() => setEnabling(true)}
                    onRequest={setRequesting}
                />

                <Card title="Account">
                    <dl className="m-0 flex flex-col gap-2.5 text-[13px]">
                        <Row label="AWS account">{connection.account_id ?? '—'}</Row>
                        <Row label="Credentials">{modes[connection.credential_mode]}</Row>
                        {connection.role_arn && <Row label="Role ARN">{connection.role_arn}</Row>}
                        {connection.access_key_id && (
                            <Row label="Access key">
                                <span className="flex items-center gap-3">
                                    <span>
                                        …{connection.access_key_id.slice(-4)}
                                        {connection.credentials_saved_at &&
                                            ` · added ${dateTime(connection.credentials_saved_at)}`}
                                    </span>
                                    <Link
                                        href={`${base}/aws-connections/create`}
                                        className="font-sans font-semibold text-ink"
                                    >
                                        Replace keys
                                    </Link>
                                </span>
                            </Row>
                        )}
                        {external_id && (
                            <Row label="External ID">
                                <CopyField value={external_id} />
                            </Row>
                        )}
                    </dl>
                    <p className="mt-3 mb-0 text-[12.5px] text-ink-muted">
                        SES charges for what you send appear on this AWS account’s own bill.
                    </p>
                </Card>

                <Card
                    title="IAM permissions"
                    description="The policy Sesame needs, and a CloudFormation template that creates a role with it."
                    footer={
                        <>
                            <a href="/aws/iam-policy.json" className={buttonClass('secondary')}>
                                Download IAM policy
                            </a>
                            {external_id && (
                                <a
                                    href={`/aws/cloudformation.yaml?external_id=${encodeURIComponent(external_id)}`}
                                    className={buttonClass('secondary')}
                                >
                                    Download CloudFormation template
                                </a>
                            )}
                        </>
                    }
                />
            </div>
            {requesting && (
                <RequestProductionAccess
                    region={requesting}
                    base={base}
                    draft={draft}
                    onClose={() => setRequesting(null)}
                />
            )}
            {enabling && connection && (
                <EnableRegion
                    account={connection.account_id}
                    available={available}
                    enabled={regions.map((region) => region.region)}
                    onClose={() => setEnabling(false)}
                />
            )}
        </AppLayout>
    );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="grid grid-cols-[140px_1fr] items-center gap-3">
            <dt className="text-ink-muted">{label}</dt>
            <dd className="m-0 min-w-0 font-mono text-xs break-all">{children}</dd>
        </div>
    );
}

function Regions({
    regions,
    identities,
    canEnable,
    onEnable,
    onRequest,
}: {
    regions: ConnectionRegion[];
    identities: SendingIdentity[];
    canEnable: boolean;
    onEnable: () => void;
    onRequest: (region: string) => void;
}) {
    const production = regions.filter((region) => region.status === 'production').length;

    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <header className="flex flex-wrap items-start gap-3 border-b border-line px-4 py-3.5">
                <div className="mr-auto">
                    <h2 className="m-0 flex items-baseline gap-2 text-[15px]">
                        Regions
                        <span className="text-xs font-normal text-ink-muted">
                            {regions.length} enabled · {production} in production
                        </span>
                    </h2>
                    <p className="m-0 mt-0.5 text-[13px] text-ink-muted">
                        Each region is separate in SES, with its own sandbox status, quota and addresses.
                    </p>
                </div>
                {canEnable && (
                    <Button variant="secondary" onClick={onEnable}>
                        <Icon name="plus" className="size-4" />
                        Enable a region
                    </Button>
                )}
            </header>
            {regions.map((region) => (
                <RegionBlock key={region.id} region={region} identities={identities} onRequest={onRequest} />
            ))}
            {regions.length === 0 && <p className="m-0 px-4 py-4 text-ink-muted">No regions yet.</p>}
            <p className="m-0 bg-page px-4 py-2.5 text-[12.5px] text-ink-muted">
                Quotas and production access are set by AWS. Sesame sends your requests; it can’t change them itself.
            </p>
        </section>
    );
}

const wiringDots = { pending: 'bg-primary', ready: 'bg-ok', failed: 'bg-bad' } as const;

function RegionBlock({
    region,
    identities,
    onRequest,
}: {
    region: ConnectionRegion;
    identities: SendingIdentity[];
    onRequest: (region: string) => void;
}) {
    const { base } = useWorkspace();
    const here = identities.filter((identity) => identity.region === region.region);
    const addresses = here.filter((identity) => identity.kind === 'email').length;
    const domains = here.filter((identity) => identity.kind === 'domain');
    const waiting = domains.filter((domain) => domain.status !== 'verified');
    // A domain verified elsewhere but not here still needs this region's own DKIM records.
    const carried = waiting.filter((domain) =>
        identities.some(
            (other) => other.name === domain.name && other.region !== region.region && other.status === 'verified',
        ),
    );
    const sandboxed = region.status === 'sandbox' || region.status === 'review';
    const awsConsole = `https://${region.region}.console.aws.amazon.com/ses/home?region=${region.region}#/account`;
    const tile = 'flex min-h-[84px] flex-col gap-1 rounded-[12px] bg-page px-3 py-2.5 text-[13px]';
    const label = 'text-xs text-ink-muted';

    return (
        <div className="flex flex-col gap-3 border-b border-line px-4 py-4 last:border-b-0">
            <div className="flex flex-wrap items-center gap-2">
                <code className="font-mono text-[14px] font-semibold">{region.region}</code>
                <span className="text-[13px] text-ink-muted">{regionName(region.region)}</span>
                {region.status === 'review' ? (
                    <>
                        <RegionStatus status="sandbox" />
                        <Pill tone="warn">Production access under review</Pill>
                    </>
                ) : (
                    <RegionStatus status={region.status} />
                )}
                <span className="ml-auto flex items-center gap-2">
                    {region.status === 'sandbox' && (
                        <Button size="sm" onClick={() => onRequest(region.region)}>
                            Request production access
                        </Button>
                    )}
                    <ButtonLink href={`${base}/identities?add=address`} variant="secondary" size="sm">
                        <Icon name="plus" className="size-3.5" />
                        Add address or domain
                    </ButtonLink>
                    <Menu
                        label={`${region.region} options`}
                        items={[
                            {
                                label: 'Add address or domain',
                                onSelect: () => router.visit(`${base}/identities?add=address`),
                            },
                            ...(region.receiving_status === null
                                ? [{ label: 'Set up receiving', onSelect: () => router.visit(`${base}/inboxes?add=1`) }]
                                : []),
                            { label: 'Open in the AWS console ↗', onSelect: () => window.open(awsConsole, '_blank') },
                        ]}
                    />
                </span>
            </div>

            <div className="grid grid-cols-2 gap-2 md:grid-cols-[1.45fr_1fr_1fr_1fr_1fr]">
                <div className={tile}>
                    <span className={label}>Sent in the last 24 h</span>
                    <span className="font-semibold tabular-nums">
                        {number(region.sent_24h)}{' '}
                        <span className="font-normal text-ink-muted">/ {number(region.max_24h)}</span>
                    </span>
                    <span className="mt-auto">
                        <Meter used={region.sent_24h} max={region.max_24h} warn />
                    </span>
                </div>
                <div className={tile}>
                    <span className={label}>Max send rate</span>
                    <b className="font-semibold">{number(region.max_rate)} per second</b>
                    {sandboxed ? (
                        <span className={label}>Verified recipients only</span>
                    ) : (
                        <a href={awsConsole} target="_blank" rel="noopener" className="text-xs font-semibold">
                            Request higher limits ↗
                        </a>
                    )}
                </div>
                <div className={tile}>
                    <span className={label}>Event delivery</span>
                    <b className="flex items-center gap-1.5 font-semibold">
                        <span className={`size-2 rounded-full ${wiringDots[region.wiring_status]}`} />
                        {wiring[region.wiring_status].label}
                    </b>
                    <span className={`${label} ${region.wiring_error ? 'text-bad' : ''}`}>
                        {region.wiring_error ??
                            (region.wiring_status === 'pending'
                                ? 'Creating queue and topic'
                                : region.last_event_at
                                  ? `Last event ${clock(region.last_event_at)}`
                                  : 'No events yet')}
                    </span>
                </div>
                <div className={tile}>
                    <span className={label}>Receiving</span>
                    <b className="flex items-center gap-1.5 font-semibold">
                        <span
                            className={`size-2 rounded-full ${region.receiving_status ? wiringDots[region.receiving_status] : 'bg-field'}`}
                        />
                        {region.receiving_status === 'ready'
                            ? 'Set up'
                            : region.receiving_status === 'pending'
                              ? 'Setting up'
                              : region.receiving_status === 'failed'
                                ? 'Failed'
                                : 'Not set up'}
                    </b>
                    {region.receiving_status === null ? (
                        <Link href={`${base}/inboxes?add=1`} className="text-xs font-semibold">
                            Set up receiving
                        </Link>
                    ) : (
                        <span className={`${label} ${region.receiving_error ? 'text-bad' : ''}`}>
                            {region.receiving_error ?? 'Sesame’s rules in your active rule set'}
                        </span>
                    )}
                </div>
                <div className={tile}>
                    <span className={label}>Sends from here</span>
                    <b className="font-semibold">
                        {addresses} address{addresses === 1 ? '' : 'es'}
                    </b>
                    <span className={label}>
                        {domains.length} domain{domains.length === 1 ? '' : 's'}
                        {waiting.length > 0 && ` · ${waiting.length} waiting for DNS`}
                    </span>
                </div>
            </div>

            {region.status === 'review' && (
                <Notice tone="warn" icon="clock">
                    <b>AWS is reviewing your production access request</b>
                    {region.pa_requested_at && ` · sent ${dateTime(region.pa_requested_at)}`}. It usually takes about a
                    day, and AWS can refuse it. Until then, sandbox limits apply.
                </Notice>
            )}
            {region.status === 'sandbox' && (
                <Notice icon="shield">
                    <b>In the sandbox</b> · {number(region.max_24h)} emails per 24 h, {number(region.max_rate)} per
                    second, only to verified recipients. Production access is a request AWS reviews.
                </Notice>
            )}
            {carried.map((domain) => (
                <Notice key={domain.id} icon="globe">
                    <span className="mr-auto">
                        <b>{domain.name}</b> needs its own DKIM records to send from this region. Its records in other
                        regions don’t carry over.
                    </span>
                    <ButtonLink href={`${base}/identities/${domain.id}`} variant="secondary" size="sm">
                        Show DNS records
                    </ButtonLink>
                </Notice>
            ))}
        </div>
    );
}

function Notice({
    tone,
    icon,
    children,
}: {
    tone?: 'warn';
    icon: 'clock' | 'shield' | 'globe';
    children: React.ReactNode;
}) {
    return (
        <div
            className={`flex items-center gap-3 rounded-[12px] border px-3.5 py-2.5 text-[13px] ${tone === 'warn' ? 'border-primary/40 bg-warn-bg' : 'border-line bg-page'}`}
        >
            <Icon name={icon} className={`size-4 flex-none ${tone === 'warn' ? 'text-warn' : 'text-ink-muted'}`} />
            <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-1 gap-y-2">{children}</span>
        </div>
    );
}
