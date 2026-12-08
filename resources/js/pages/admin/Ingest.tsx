import { router } from '@inertiajs/react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AdminLayout from '@/layouts/AdminLayout';
import { ago, clock, number } from '@/lib/format';
import { type RegionHealth, backingUp } from '@/lib/ingest';

interface Props {
    regions: RegionHealth[];
    drops: { reason: string; count: number }[];
    can_operate: boolean;
}

export default function Ingest({ regions, drops, can_operate }: Props) {
    const dropped = drops.reduce((total, drop) => total + drop.count, 0);
    const accounts = new Set(regions.map((region) => region.account)).size;

    return (
        <AdminLayout title="Event ingest">
            <PageHeader
                title="Event ingest"
                description="How SES deliveries, bounces and complaints come back from every connected AWS account."
            />

            <Card
                title="Regions"
                description="SES events reach Sesame through an SQS queue in each region. Dead letters are events that failed five times."
                flush
            >
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Region</th>
                            <th>Status</th>
                            <th className="max-md:hidden">Last event</th>
                            <th className="text-right!">Waiting</th>
                            <th className="text-right!">Dead letters</th>
                            <th />
                        </tr>
                    </thead>
                    <tbody>
                        {regions.map((region) => (
                            <tr key={region.id}>
                                <td>
                                    <code className="font-mono text-[12.5px]">{region.region}</code>
                                    {accounts > 1 && (
                                        <div className="text-xs text-ink-muted">{region.account ?? 'Platform'}</div>
                                    )}
                                </td>
                                <td>
                                    <IngestStatus region={region} />
                                </td>
                                <td className="text-ink-muted max-md:hidden">
                                    {region.last_event_at
                                        ? `${clock(region.last_event_at)} · ${ago(region.last_event_at)}`
                                        : 'Never'}
                                </td>
                                <td className={`text-right tabular-nums ${backingUp(region) ? 'text-warn' : ''}`}>
                                    {region.waiting === null ? '—' : number(region.waiting)}
                                </td>
                                <td className={`text-right tabular-nums ${region.dead_letters ? 'text-bad' : ''}`}>
                                    {region.dead_letters === null ? '—' : number(region.dead_letters)}
                                </td>
                                <td className="text-right">
                                    {can_operate && !!region.dead_letters && (
                                        <Button
                                            variant="secondary"
                                            onClick={() =>
                                                router.post(
                                                    '/admin/dead-letter-replays',
                                                    { connection_region_id: region.id },
                                                    { preserveScroll: true },
                                                )
                                            }
                                        >
                                            Replay dead letters
                                        </Button>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {regions.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No regions connected yet.</p>}
                <p className="m-0 border-t border-line px-3.5 py-3 text-[12.5px] text-ink-muted">
                    Dropped events came from a topic or configuration set Sesame doesn’t know, or couldn’t be read. Last
                    7 days: {number(dropped)}.
                </p>
            </Card>
        </AdminLayout>
    );
}

function IngestStatus({ region }: { region: RegionHealth }) {
    if (!region.readable) {
        return <Pill tone="bad">Can’t read events</Pill>;
    }
    if (region.wiring_status !== 'ready') {
        return <Pill status={region.wiring_status}>{region.wiring_status}</Pill>;
    }

    return backingUp(region) ? <Pill tone="warn">Backing up</Pill> : <Pill status="active">Receiving</Pill>;
}
