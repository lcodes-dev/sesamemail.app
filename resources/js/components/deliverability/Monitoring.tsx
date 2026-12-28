import { router } from '@inertiajs/react';
import { useState } from 'react';

import { percent } from '@/components/Stats';
import Card from '@/components/ui/Card';
import Tabs from '@/components/ui/Tabs';
import { day, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';

export interface DeliveryStats {
    group: string;
    sent: number;
    delivered: number;
    delayed: number;
    hard_bounced: number;
    soft_bounced: number;
    complained: number;
    opened: number;
    clicked: number;
    unsubscribed: number;
}

export interface Look {
    days: number;
    provider: string;
}

type MetricName = 'sent' | 'delivered' | 'opened' | 'clicked' | 'hard_bounced' | 'complained' | 'delayed';

const metrics: Record<MetricName, { name: string; of?: 'sent' | 'delivered'; digits?: number }> = {
    sent: { name: 'Sent' },
    delivered: { name: 'Delivered', of: 'sent' },
    opened: { name: 'Opened', of: 'delivered' },
    clicked: { name: 'Clicked', of: 'delivered' },
    hard_bounced: { name: 'Bounced', of: 'sent', digits: 2 },
    complained: { name: 'Marked as spam', of: 'delivered', digits: 2 },
    delayed: { name: 'Delayed', of: 'sent' },
};

function valueOf(row: DeliveryStats, metric: MetricName) {
    const { of } = metrics[metric];

    return of ? (row[of] ? row[metric] / row[of] : 0) : row[metric];
}

function written(row: DeliveryStats, metric: MetricName) {
    const { of, digits } = metrics[metric];

    return of ? percent(row[metric], row[of], digits) : number(row[metric]);
}

export default function Monitoring({
    look,
    days,
    providers,
}: {
    look: Look;
    days?: DeliveryStats[];
    providers?: DeliveryStats[];
}) {
    const { base } = useWorkspace();
    const [metric, setMetric] = useState<MetricName>('sent');
    const show = (next: Partial<Look>) => {
        const { days, provider } = { ...look, ...next };
        router.get(
            `${base}/deliverability`,
            { tab: 'monitoring', days, ...(provider ? { provider } : {}) },
            { preserveState: true, preserveScroll: true, only: ['look', 'days', 'providers'], replace: true },
        );
    };

    return (
        <Card
            title={
                <select
                    aria-label="What to show"
                    value={metric}
                    onChange={(event) => setMetric(event.target.value as MetricName)}
                    className="h-8 cursor-pointer rounded-control border border-line bg-surface px-2 text-ui font-semibold max-sm:w-24"
                >
                    {Object.entries(metrics).map(([value, { name }]) => (
                        <option key={value} value={value}>
                            {name}
                        </option>
                    ))}
                </select>
            }
            actions={
                <>
                    <select
                        aria-label="Provider"
                        value={look.provider}
                        onChange={(event) => show({ provider: event.target.value })}
                        className="h-8 w-40 cursor-pointer max-sm:w-24 rounded-control border border-line bg-surface px-2 text-ui"
                    >
                        <option value="">All providers</option>
                        {(providers ?? []).map((row) => (
                            <option key={row.group} value={row.group}>
                                {label(row.group)}
                            </option>
                        ))}
                    </select>
                    <Tabs
                        options={{ 7: '7 days', 30: '30', 90: '90' }}
                        value={String(look.days) as '7' | '30' | '90'}
                        onChange={(days) => show({ days: Number(days) })}
                    />
                </>
            }
            flush
        >
            <DayChart days={days} length={look.days} metric={metric} />
            {providers && providers.length > 0 && (
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Provider</th>
                            <th className="text-right">Sent</th>
                            <th className="text-right max-sm:hidden">Delivered</th>
                            <th className="text-right">Opened</th>
                            <th className="text-right max-sm:hidden">Clicked</th>
                            <th className="text-right">Bounced</th>
                            <th className="text-right">Spam</th>
                        </tr>
                    </thead>
                    <tbody>
                        {providers.map((row) => (
                            <tr key={row.group} className="tabular-nums">
                                <td className="font-semibold">{label(row.group)}</td>
                                <td className="text-right">{number(row.sent)}</td>
                                <td className="text-right max-sm:hidden">{written(row, 'delivered')}</td>
                                <td className="text-right">{written(row, 'opened')}</td>
                                <td className="text-right max-sm:hidden">{written(row, 'clicked')}</td>
                                <td className="text-right">{written(row, 'hard_bounced')}</td>
                                <td className="text-right">{written(row, 'complained')}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}
        </Card>
    );
}

const empty = {
    sent: 0,
    delivered: 0,
    delayed: 0,
    hard_bounced: 0,
    soft_bounced: 0,
    complained: 0,
    opened: 0,
    clicked: 0,
    unsubscribed: 0,
};

function DayChart({ days, length, metric }: { days?: DeliveryStats[]; length: number; metric: MetricName }) {
    const [hovered, setHovered] = useState<number | null>(null);
    if (!days) {
        return <p className="m-0 h-52 px-3.5 py-3 text-ui text-ink-muted">Counting…</p>;
    }
    const byDay = new Map(days.map((row) => [row.group, row]));
    const today = Date.now();
    const rows = Array.from({ length }, (_, index) => {
        const group = new Date(today - (length - 1 - index) * 86_400_000).toISOString().slice(0, 10);

        return byDay.get(group) ?? { ...empty, group };
    });
    const top = Math.max(...rows.map((row) => valueOf(row, metric)));
    if (top === 0) {
        return (
            <p className="m-0 grid h-52 place-items-center px-3.5 text-center text-ui text-ink-muted">
                Nothing in the last {length} days.
            </p>
        );
    }
    const shown = hovered === null ? null : rows[hovered];
    const highest = rows.find((row) => valueOf(row, metric) === top) ?? rows[0];

    return (
        <figure className="m-0 px-3.5 pt-3 pb-3" onMouseLeave={() => setHovered(null)}>
            <figcaption className="mb-2 flex h-5 text-xs text-ink-muted">
                {shown ? (
                    <span>
                        <b className="text-ink tabular-nums">{written(shown, metric)}</b> on {day(shown.group)}
                        {metrics[metric].of && ` · ${number(shown[metric])} of ${number(shown[metrics[metric].of])}`}
                    </span>
                ) : (
                    <span>
                        Highest {written(highest, metric)} on {day(highest.group)}
                    </span>
                )}
            </figcaption>
            <div className="flex h-36 items-end border-b border-line">
                {rows.map((row, index) => (
                    <button
                        key={row.group}
                        type="button"
                        aria-label={`${day(row.group)}: ${written(row, metric)}`}
                        onMouseEnter={() => setHovered(index)}
                        onFocus={() => setHovered(index)}
                        onBlur={() => setHovered(null)}
                        className="flex h-full min-w-0 flex-1 items-end border-0 bg-transparent p-0 px-px outline-none hover:bg-fill focus-visible:bg-fill"
                    >
                        <span
                            className={`mx-auto block w-full max-w-6 rounded-t-[4px] ${hovered === index ? 'bg-primary' : 'bg-primary/60'}`}
                            style={{ height: `${(valueOf(row, metric) / top) * 100}%` }}
                        />
                    </button>
                ))}
            </div>
            <div className="mt-1 flex justify-between text-xs text-ink-muted">
                <span>{day(rows[0].group)}</span>
                <span>Today</span>
            </div>
        </figure>
    );
}
