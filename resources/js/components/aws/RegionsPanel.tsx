import { Link, router } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import RegionStatus from '@/components/aws/RegionStatus';
import { checkCopy } from '@/components/aws/RequestProductionAccess';
import Button, { ButtonLink, buttonClass } from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import Menu from '@/components/ui/Menu';
import Meter from '@/components/ui/Meter';
import Notice from '@/components/ui/Notice';
import Pill from '@/components/ui/Pill';
import { wiringPills } from '@/lib/aws';
import { clock, dateTime, number, regionName } from '@/lib/format';
import { useCopy, useWorkspace } from '@/lib/hooks';
import { type ReadinessCheck, checkNames, supportCaseUrl, whatWeChanged } from '@/lib/productionAccess';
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
    domain,
    readiness,
}: {
    regions: ConnectionRegion[];
    identities: SendingIdentity[];
    canEnable: boolean;
    onEnable: () => void;
    onRequest: (region: string) => void;
    /** The workspace's sending domain, for the "What we changed" part of a reply after a decline. */
    domain: string | null;
    /** The readiness checks of a region, loaded while a request is prepared or after a decline. */
    readiness: { region: string; checks: ReadinessCheck[] } | null;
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
                <RegionBlock
                    key={region.id}
                    region={region}
                    identities={identities}
                    onRequest={onRequest}
                    domain={domain}
                    readiness={readiness?.region === region.region ? readiness.checks : undefined}
                />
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
    domain,
    readiness,
}: {
    region: ConnectionRegion;
    identities: SendingIdentity[];
    onRequest: (region: string) => void;
    domain: string | null;
    readiness: ReadinessCheck[] | undefined;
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
    const declined =
        region.status === 'sandbox' && (region.pa_review_status === 'denied' || region.pa_review_status === 'closed');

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
                {declined && <Pill tone="bad">Declined</Pill>}
                <span className="ml-auto flex items-center gap-2">
                    {region.status === 'sandbox' && !declined && (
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
                            {
                                label: 'Open in the AWS console ↗',
                                onSelect: () => window.open(awsConsole, '_blank', 'noopener,noreferrer'),
                            },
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
                        <a
                            href={awsConsole}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="text-xs font-semibold"
                        >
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

            {region.status === 'review' && <UnderReview region={region} />}
            {declined && <Declined region={region} domain={domain} readiness={readiness} />}
            {region.status === 'production' && region.pa_review_status === 'granted' && <Granted region={region} />}
            {region.status === 'sandbox' && !declined && (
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

function CaseLink({ region, primary = false }: { region: ConnectionRegion; primary?: boolean }) {
    return region.pa_case_id ? (
        <a
            href={supportCaseUrl(region.pa_case_id)}
            target="_blank"
            rel="noopener noreferrer"
            className={buttonClass(primary ? 'primary' : 'secondary', 'sm')}
        >
            Open case in AWS Support ↗
        </a>
    ) : null;
}

const remindAfter = 72 * 60 * 60 * 1000;

function UnderReview({ region }: { region: ConnectionRegion }) {
    const copy = useCopy();
    const contact = region.pa_contact ?? 'your AWS account’s email address';
    const caseId = region.pa_case_id && ` · case ${region.pa_case_id}`;
    const waiting =
        region.pa_reminded_at !== null ||
        (region.pa_requested_at !== null && Date.now() - new Date(region.pa_requested_at).getTime() >= remindAfter);
    const actions = (
        <span className="flex flex-wrap gap-2">
            <CaseLink region={region} primary={waiting} />
            {region.pa_use_case && (
                <Button variant="secondary" size="sm" onClick={() => copy(region.pa_use_case ?? '')}>
                    Copy your answer
                </Button>
            )}
        </span>
    );

    return (
        <Notice tone="warn" icon="clock" className="rounded-xl border border-primary/40" action={actions}>
            {waiting ? (
                <>
                    <b>No answer from AWS after 3 days</b>
                    {caseId}. AWS often waits on a question it sent to {contact}. Check that inbox and the case, and
                    reply there.
                </>
            ) : (
                <>
                    <b>AWS is reviewing your request</b>
                    {region.pa_requested_at && ` · sent ${dateTime(region.pa_requested_at)}`}
                    {caseId}. AWS usually answers within 24 hours and may ask for more detail by email to {contact}.
                    Reply in the case. Until then, sandbox limits apply.
                </>
            )}
        </Notice>
    );
}

function Declined({
    region,
    domain,
    readiness,
}: {
    region: ConnectionRegion;
    domain: string | null;
    readiness: ReadinessCheck[] | undefined;
}) {
    const { base } = useWorkspace();
    const copy = useCopy();
    const open = readiness?.filter((check) => !check.ready) ?? [];
    const updated = `${region.pa_use_case ?? ''}\n\n${whatWeChanged(readiness ?? [], domain)}`.trim();
    const buttons = (
        <span className="mt-2.5 flex flex-wrap items-center gap-2">
            <Button size="sm" onClick={() => copy(updated)}>
                Copy updated answer
            </Button>
            <CaseLink region={region} />
        </span>
    );

    if (region.pa_review_status === 'closed') {
        return (
            <Notice tone="bad" icon="info" className="rounded-xl border border-bad/40">
                <span className="text-ink">
                    <b>
                        AWS won’t take a new request while
                        {region.pa_case_id ? ` case ${region.pa_case_id}` : ' your last case'} is closed.
                    </b>{' '}
                    Reply in that case with your updated answer to reopen it.
                </span>
                {buttons}
            </Notice>
        );
    }

    const steps: React.ReactNode[] = [
        open.length > 0 ? (
            <>
                Fix the open items:{' '}
                {open.map((check, index) => {
                    const fix = checkCopy(check, base).fix;
                    const name = checkNames[check.key];

                    return (
                        <span key={check.key}>
                            {index > 0 && ', '}
                            {fix ? <Link href={fix}>{name}</Link> : name}
                        </span>
                    );
                })}
                .
            </>
        ) : (
            'Check that your answer still matches how you send.'
        ),
        'Reply in the same case with your updated answer. Opening a new case slows things down.',
        'Don’t request other regions meanwhile.',
    ];

    return (
        <Notice tone="bad" icon="info" className="rounded-xl border border-bad/40">
            <span className="text-ink">
                <b>AWS declined production access</b>
                {region.pa_case_id && ` · case ${region.pa_case_id}`}
            </span>
            <ol className="m-0 mt-2 flex list-none flex-col gap-1.5 p-0 text-ink">
                {steps.map((step, index) => (
                    <li key={index} className="flex items-start gap-2">
                        <span className="grid size-[18px] flex-none place-items-center rounded-full bg-bad-seed text-[11px] font-semibold text-bad-seed-ink">
                            {index + 1}
                        </span>
                        <span>{step}</span>
                    </li>
                ))}
            </ol>
            {buttons}
            <span className="mt-1.5 block text-xs text-ink-muted">
                Adds a short “What we changed” part to your answer.
            </span>
        </Notice>
    );
}

function Granted({ region }: { region: ConnectionRegion }) {
    const key = `production-access-granted:${region.id}`;
    const [dismissed, setDismissed] = useState(false);

    useEffect(() => {
        if (localStorage.getItem(key) !== null) {
            setDismissed(true);
        }
    }, [key]);

    if (dismissed) {
        return null;
    }

    return (
        <Notice
            tone="ok"
            icon="shield"
            className="rounded-xl"
            action={
                <button
                    type="button"
                    aria-label="Dismiss"
                    onClick={() => {
                        localStorage.setItem(key, '1');
                        setDismissed(true);
                    }}
                    className="grid size-7 cursor-pointer place-items-center rounded-lg text-lg text-ok hover:bg-ok/10"
                >
                    ×
                </button>
            }
        >
            <b>Production access granted.</b> You can now send to anyone, up to {number(region.max_24h)} emails a day
            and {number(region.max_rate)} per second.
        </Notice>
    );
}
