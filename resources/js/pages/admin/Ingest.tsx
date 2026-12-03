import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AdminLayout from '@/layouts/AdminLayout';
import { dateTime, number } from '@/lib/format';

interface Region {
    id: string;
    workspace: string | null;
    account_id: string | null;
    connection_status: string;
    region: string;
    wiring_status: string;
    last_event_at: string | null;
    backlog: number | null;
    dead_letters: number | null;
}

interface Props {
    regions: Region[];
    drops: { reason: string; count: number }[];
}

const dropLabels: Record<string, string> = {
    unregistered_source: 'from a topic Sesame doesn’t know',
    unregistered_config_set: 'for a configuration set Sesame doesn’t know',
    malformed: 'that couldn’t be read',
};

export default function Ingest({ regions, drops }: Props) {
    return (
        <AdminLayout title="Event ingest">
            <PageHeader title="Event ingest" description="How SES events reach Sesame from every connected region." />

            <div className="flex flex-col gap-3">
                <Card flush>
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Account</th>
                                <th>Region</th>
                                <th>Status</th>
                                <th className="max-md:hidden">Last event</th>
                                <th className="text-right!">Waiting</th>
                                <th className="text-right!">Dead letters</th>
                            </tr>
                        </thead>
                        <tbody>
                            {regions.map((region) => (
                                <tr key={region.id}>
                                    <td>
                                        <b className="font-semibold">{region.workspace ?? 'Platform'}</b>
                                        <div className="font-mono text-xs text-ink-muted">{region.account_id}</div>
                                    </td>
                                    <td>
                                        <code className="font-mono text-[12.5px]">{region.region}</code>
                                    </td>
                                    <td>
                                        {region.connection_status === 'degraded' ? (
                                            <Pill tone="bad">Can’t read events</Pill>
                                        ) : (
                                            <Pill
                                                status={
                                                    region.wiring_status === 'ready' ? 'active' : region.wiring_status
                                                }
                                            >
                                                {region.wiring_status === 'ready' ? 'Reading' : region.wiring_status}
                                            </Pill>
                                        )}
                                    </td>
                                    <td className="text-ink-muted max-md:hidden">
                                        {region.last_event_at ? dateTime(region.last_event_at) : 'Never'}
                                    </td>
                                    <td className="text-right tabular-nums">
                                        {region.backlog === null ? '—' : number(region.backlog)}
                                    </td>
                                    <td
                                        className={`text-right tabular-nums ${region.dead_letters ? 'font-semibold text-bad' : ''}`}
                                    >
                                        {region.dead_letters === null ? '—' : number(region.dead_letters)}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {regions.length === 0 && (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">No regions connected yet.</p>
                    )}
                </Card>

                <Card title="Dropped in the last 7 days">
                    {drops.length === 0 ? (
                        <p className="m-0 text-ink-muted">Nothing was dropped.</p>
                    ) : (
                        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13.5px]">
                            {drops.map((drop) => (
                                <li key={drop.reason}>
                                    <b className="tabular-nums">{number(drop.count)}</b> events{' '}
                                    {dropLabels[drop.reason] ?? drop.reason}
                                </li>
                            ))}
                        </ul>
                    )}
                </Card>
            </div>
        </AdminLayout>
    );
}
