import { Link, router } from '@inertiajs/react';

import RegionStatus from '@/components/aws/RegionStatus';
import Button, { ButtonLink } from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import Menu from '@/components/ui/Menu';
import Meter from '@/components/ui/Meter';
import Notice from '@/components/ui/Notice';
import Pill from '@/components/ui/Pill';
import { wiringPills } from '@/lib/aws';
import { clock, dateTime, number, regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { ConnectionRegion } from '@/types';

export interface SendingIdentity {
    id: string;
    name: string;
    kind: 'domain' | 'email';
    region: string;
    status: 'pending' | 'verifying' | 'verified' | 'failed';
}

export default function RegionsPanel({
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
                    <p className="m-0 mt-0.5 text-ui text-ink-muted">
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
            <p className="m-0 bg-page px-4 py-2.5 text-ui text-ink-muted">
                Quotas and production access are set by AWS. Sesame sends your requests; it can’t change them itself.
            </p>
        </section>
    );
}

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
    const tile = 'flex min-h-[84px] flex-col gap-1 rounded-xl bg-page px-3 py-2.5 text-ui';
    const label = 'text-xs text-ink-muted';
    const wiring = wiringPills[region.wiring_status];

    return (
        <div className="flex flex-col gap-3 border-b border-line px-4 py-4 last:border-b-0">
            <div className="flex flex-wrap items-center gap-2">
                <code className="font-mono text-sm font-semibold">{region.region}</code>
                <span className="text-ui text-ink-muted">{regionName(region.region)}</span>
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
                        <span className={`size-2 rounded-full ${wiring.dot}`} />
                        {wiring.label}
                    </b>
                    <span className={`${label} ${region.wiring_error ? 'text-bad' : ''}`}>
                        {region.wiring_error ??
                            (region.wiring_status === 'pending'
                                ? 'Creating SNS topic and webhook'
                                : region.last_event_at
                                  ? `Last event ${clock(region.last_event_at)}`
                                  : 'No events yet')}
                    </span>
                </div>
                <div className={tile}>
                    <span className={label}>Receiving</span>
                    <b className="flex items-center gap-1.5 font-semibold">
                        <span
                            className={`size-2 rounded-full ${region.receiving_status ? wiringPills[region.receiving_status].dot : 'bg-field'}`}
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
                <Notice tone="warn" icon="clock" className="rounded-xl border border-primary/40">
                    <b>AWS is reviewing your production access request</b>
                    {region.pa_requested_at && ` · sent ${dateTime(region.pa_requested_at)}`}. It usually takes about a
                    day, and AWS can refuse it. Until then, sandbox limits apply.
                </Notice>
            )}
            {region.status === 'sandbox' && (
                <Notice icon="shield" className="rounded-xl border border-line bg-page">
                    <b>In the sandbox</b> · {number(region.max_24h)} emails per 24 h, {number(region.max_rate)} per
                    second, only to verified recipients. Production access is a request AWS reviews.
                </Notice>
            )}
            {carried.map((domain) => (
                <Notice
                    key={domain.id}
                    icon="globe"
                    className="rounded-xl border border-line bg-page"
                    action={
                        <ButtonLink href={`${base}/identities/${domain.id}`} variant="secondary" size="sm">
                            Show DNS records
                        </ButtonLink>
                    }
                >
                    <b>{domain.name}</b> needs its own DKIM records to send from this region. Its records in other
                    regions don’t carry over.
                </Notice>
            ))}
        </div>
    );
}
