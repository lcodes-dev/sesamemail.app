import Card from '@/components/ui/Card';
import Pill from '@/components/ui/Pill';
import { ago, clock, number } from '@/lib/format';
import type { RegionHealth } from '@/lib/ingest';

export interface DroppedEvents {
    reason: string;
    count: number;
}

interface Props {
    title?: string;
    regions: RegionHealth[];
    drops: DroppedEvents[] | null;
}

export default function IngestCard({ title = 'Regions', regions, drops }: Props) {
    const dropped = drops?.reduce((total, drop) => total + drop.count, 0) ?? 0;
    const accounts = new Set(regions.map((region) => region.account)).size;

    return (
        <Card
            title={title}
            description="SES events are pushed to Sesame through an SNS HTTPS webhook in each region."
            flush
        >
            <table className="data-table">
                <thead>
                    <tr>
                        <th>Region</th>
                        <th>Status</th>
                        <th className="max-md:hidden">Last event</th>
                    </tr>
                </thead>
                <tbody>
                    {regions.map((region) => (
                        <tr key={region.id}>
                            <td>
                                <code className="font-mono text-ui">{region.region}</code>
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
                        </tr>
                    ))}
                </tbody>
            </table>
            {regions.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No regions connected yet.</p>}
            {drops !== null && (
                <p className="m-0 border-t border-line px-3.5 py-3 text-ui text-ink-muted">
                    Dropped events came from a topic or configuration set Sesame doesn’t know, or couldn’t be read. Last
                    7 days: {number(dropped)}.
                </p>
            )}
        </Card>
    );
}

function IngestStatus({ region }: { region: RegionHealth }) {
    if (!region.readable) {
        return <Pill tone="bad">Can’t read events</Pill>;
    }
    if (region.wiring_status !== 'ready') {
        return <Pill status={region.wiring_status}>{region.wiring_status}</Pill>;
    }

    return <Pill status="active">Receiving</Pill>;
}
