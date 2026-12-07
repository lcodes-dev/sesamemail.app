import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import ServeTenants, { type Statement } from '@/components/ServeTenants';
import AdminLayout from '@/layouts/AdminLayout';
import { ago, clock, dateTime, number } from '@/lib/format';
import { type RegionHealth, backingUp } from '@/lib/ingest';

interface Connection {
    id: string;
    workspace: string | null;
    account_id: string | null;
    serves_tenants: boolean;
    regions: string[];
    accepted: { by: string; at: string; version: string } | null;
}

interface Props extends Statement {
    connections: Connection[];
    regions: RegionHealth[];
    drops: { reason: string; count: number }[];
    can_operate: boolean;
}

export default function Settings({ connections, regions, drops, can_operate, ...statement }: Props) {
    const [accepting, setAccepting] = useState<Connection | null>(null);
    const serving = connections.some((connection) => connection.serves_tenants);
    const dropped = drops.reduce((total, drop) => total + drop.count, 0);

    return (
        <AdminLayout title="Settings">
            <PageHeader
                title="Settings"
                description="The shared AWS account tenants send through, and the event pipeline that brings their deliveries back."
            />

            <div className="flex flex-col gap-3">
                <Card
                    title="Shared AWS"
                    description="The AWS account tenant workspaces send through. Each tenant gets its own SES tenant in it."
                    flush
                >
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Account</th>
                                <th className="max-md:hidden">Regions</th>
                                <th>Tenant serving</th>
                                <th />
                            </tr>
                        </thead>
                        <tbody>
                            {connections.map((connection) => (
                                <tr key={connection.id}>
                                    <td>
                                        <b className="font-semibold">{connection.workspace ?? 'Platform'}</b>
                                        <div className="font-mono text-xs text-ink-muted">{connection.account_id}</div>
                                    </td>
                                    <td className="font-mono text-[12.5px] max-md:hidden">
                                        {connection.regions.join(', ')}
                                    </td>
                                    <td>
                                        {connection.serves_tenants ? (
                                            <Pill status="active">On</Pill>
                                        ) : (
                                            <Pill tone="neutral">Off</Pill>
                                        )}
                                        <div className="mt-1 text-xs text-ink-muted">
                                            {connection.accepted
                                                ? `Accepted by ${connection.accepted.by}, ${dateTime(connection.accepted.at)}`
                                                : 'New tenants can’t be created'}
                                        </div>
                                    </td>
                                    <td className="text-right">
                                        {can_operate && !serving && (
                                            <Button variant="secondary" onClick={() => setAccepting(connection)}>
                                                Serve tenants
                                            </Button>
                                        )}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {connections.length === 0 && (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">Connect an AWS account to a workspace first.</p>
                    )}
                </Card>

                <Card
                    title="Event ingest"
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
                                        {connections.length > 1 && (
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
                    {regions.length === 0 && (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">No regions connected yet.</p>
                    )}
                    <p className="m-0 border-t border-line px-3.5 py-3 text-[12.5px] text-ink-muted">
                        Dropped events came from a topic or configuration set Sesame doesn’t know, or couldn’t be read.
                        Last 7 days: {number(dropped)}.
                    </p>
                </Card>
            </div>

            {accepting && <ServeTenants account={accepting} {...statement} onClose={() => setAccepting(null)} />}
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
