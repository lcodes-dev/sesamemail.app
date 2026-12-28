import { Link, router } from '@inertiajs/react';

import { rate } from '@/components/Stats';
import RegionStatus from '@/components/aws/RegionStatus';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Meter from '@/components/ui/Meter';
import Pill from '@/components/ui/Pill';
import ProgressBar from '@/components/ui/ProgressBar';
import { wiringPills } from '@/lib/aws';
import type { DashboardRegion } from '@/lib/dashboardNeeds';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

export interface SendingNow {
    id: string;
    name: string;
    list_name: string;
    status: 'sending' | 'paused';
    total: number;
    sent: number;
    failed: number;
    rate: number;
    remaining: number;
    delivered: number;
    opened: number;
    clicked: number;
    unsubscribed: number;
}

/** The small links in a card's header: where to go next from what the card shows. */
export function CardLinks({ links }: { links: { label: string; href: string }[] }) {
    return (
        <span className="flex items-center gap-3">
            {links.map((link) => (
                <Link key={link.href} href={link.href} className="text-ui font-semibold whitespace-nowrap no-underline">
                    {link.label}
                </Link>
            ))}
        </span>
    );
}

export function SendingNowCard({ campaign }: { campaign: SendingNow }) {
    const { base } = useWorkspace();
    const path = `${base}/campaigns/${campaign.id}`;
    const done = campaign.total - campaign.remaining;
    const progress = campaign.total ? Math.round((done / campaign.total) * 100) : 0;
    const minutes = Math.ceil(campaign.remaining / campaign.rate / 60);
    const paused = campaign.status === 'paused';

    return (
        <Card
            title="Sending now"
            actions={
                <>
                    <CardLinks links={[{ label: 'View campaign', href: path }]} />
                    <Button
                        variant="secondary"
                        onClick={() =>
                            paused
                                ? router.delete(`${path}/pause`, { preserveScroll: true })
                                : router.post(`${path}/pause`, {}, { preserveScroll: true })
                        }
                    >
                        {paused ? '▶ Resume' : '❚❚ Pause'}
                    </Button>
                </>
            }
            flush
        >
            <div className="flex flex-col gap-2 border-b border-line px-3.5 py-3">
                <div className="flex items-center gap-2">
                    <span className={`size-2 rounded-full ${paused ? 'bg-warn' : 'bg-ok'}`} />
                    <Link href={path} className="font-semibold text-ink">
                        {campaign.name}
                    </Link>
                    <span className="text-ink-muted">
                        {campaign.list_name ? `to ${campaign.list_name}` : 'from your app'}
                    </span>
                    <b className="ml-auto font-display text-[22px] tabular-nums">{progress}%</b>
                </div>
                <ProgressBar percent={progress} striped={!paused} />
                <div className="flex text-ui text-ink-muted tabular-nums">
                    {number(done)} of {number(campaign.total)}
                    {campaign.failed > 0 && ` · ${number(campaign.failed)} failed`}
                    <span className="ml-auto">
                        {paused ? 'Paused' : `${campaign.rate}/s`}
                        {!paused && campaign.remaining > 0 && ` · ETA ${minutes} min`}
                    </span>
                </div>
            </div>
            <div className="flex flex-col gap-2 px-3.5 py-3">
                <p className="m-0 text-xs font-semibold text-ink-muted">
                    So far, of {number(campaign.delivered)} delivered
                </p>
                <Engagement label="Opened" count={campaign.opened} of={campaign.delivered} />
                <Engagement label="Clicked" count={campaign.clicked} of={campaign.delivered} />
                <Engagement label="Unsubscribed" count={campaign.unsubscribed} of={campaign.delivered} />
            </div>
        </Card>
    );
}

function Engagement({ label, count, of }: { label: string; count: number; of: number }) {
    const share = rate(count, of);

    return (
        <div className="grid grid-cols-[90px_1fr_auto] items-center gap-3 text-ui">
            {label}
            <span className="h-1.5 overflow-hidden rounded-full bg-fill">
                <span className="block h-full rounded-full bg-ink/25" style={{ width: `${share * 100}%` }} />
            </span>
            <span className="text-right tabular-nums">
                <b>{number(count)}</b>{' '}
                <span className="font-mono text-xs text-ink-muted">{(share * 100).toFixed(share < 0.01 ? 2 : 1)}%</span>
            </span>
        </div>
    );
}

export function RegionsCard({ regions, firstRun }: { regions: DashboardRegion[]; firstRun: boolean }) {
    const { base } = useWorkspace();

    return (
        <Card
            title="Regions"
            actions={
                firstRun ? (
                    <span className="text-ui text-ink-muted">Found in your AWS account</span>
                ) : (
                    <CardLinks
                        links={[
                            { label: 'Add region', href: `${base}/settings/aws?enable=1` },
                            { label: 'Manage', href: `${base}/settings/aws` },
                        ]}
                    />
                )
            }
            flush
        >
            {regions.map((region) => {
                const wiring = wiringPills[region.status];

                return (
                    <div
                        key={region.region}
                        className="flex flex-col gap-2 border-b border-line px-3.5 py-3 last:border-b-0"
                    >
                        <div className="flex items-center gap-2">
                            <code className="font-mono text-ui">{region.region}</code>
                            {region.status === 'ready' ? (
                                <RegionStatus status={region.access} />
                            ) : (
                                <Pill status={wiring.status}>{wiring.label}</Pill>
                            )}
                            <span className="ml-auto font-mono text-ui text-ink-muted tabular-nums">
                                {number(region.sent_24h)} / {number(region.max_24h)}
                            </span>
                        </div>
                        <Meter used={region.sent_24h} max={region.max_24h} warn={region.access === 'sandbox'} />
                        <small className="text-xs text-ink-muted">
                            Sent today ·{' '}
                            {region.access === 'sandbox'
                                ? `${number(region.max_rate)} a second · verified recipients only`
                                : `up to ${number(region.max_rate)} emails a second`}
                        </small>
                    </div>
                );
            })}
            {regions.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No regions yet.</p>}
        </Card>
    );
}
