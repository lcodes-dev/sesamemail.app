import { router } from '@inertiajs/react';
import { useState } from 'react';

import { stateOf, type WarmUpSender } from '@/components/deliverability/Domains';
import { percent } from '@/components/Stats';
import Card from '@/components/ui/Card';
import Pill, { type Tone } from '@/components/ui/Pill';
import { dateDay, number } from '@/lib/format';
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

type MetricName = 'complained' | 'hard_bounced' | 'sent' | 'delivered' | 'opened' | 'clicked' | 'delayed';

const metrics: Record<
    MetricName,
    { name: string; of?: 'sent' | 'delivered'; digits?: number; limit?: { at: number; name: string } }
> = {
    sent: { name: 'Sent' },
    delivered: { name: 'Delivered', of: 'sent' },
    opened: { name: 'Opened', of: 'delivered' },
    clicked: { name: 'Clicked', of: 'delivered' },
    hard_bounced: { name: 'Bounces', of: 'sent', digits: 2, limit: { at: 0.05, name: 'Amazon limit 5%' } },
    complained: { name: 'Complaints', of: 'delivered', digits: 2, limit: { at: 0.003, name: 'Gmail limit 0.3%' } },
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
    senders,
}: {
    look: Look;
    days?: DeliveryStats[];
    providers?: DeliveryStats[];
    senders: WarmUpSender[];
}) {
    const { base } = useWorkspace();
    const [metric, setMetric] = useState<MetricName>('complained');
    const show = (next: Partial<Look>) => {
        const { days, provider } = { ...look, ...next };
        router.get(
            `${base}/deliverability`,
            { days, ...(provider ? { provider } : {}) },
            { preserveState: true, preserveScroll: true, only: ['look', 'days', 'providers'], replace: true },
        );
    };
    const total = (days ?? []).reduce(
        (sum, row) => ({
            ...sum,
            sent: sum.sent + row.sent,
            delivered: sum.delivered + row.delivered,
            complained: sum.complained + row.complained,
            hard_bounced: sum.hard_bounced + row.hard_bounced,
        }),
        { ...empty, group: '' },
    );

    return (
        <>
            <Card flush>
                <div className="flex flex-wrap items-center gap-x-7 gap-y-3 px-3.5 pt-3.5">
                    {(['sent', 'complained', 'hard_bounced'] as const).map((name) => (
                        <span key={name} className="flex flex-col">
                            <span className="text-xs text-ink-muted">{metrics[name].name}</span>
                            <b className="font-display text-xl leading-tight font-extrabold tabular-nums">
                                {days ? written(total, name) : '–'}
                            </b>
                        </span>
                    ))}
                    <span className="flex flex-wrap gap-2 sm:ml-auto">
                        <select
                            aria-label="What to show"
                            value={metric}
                            onChange={(event) => setMetric(event.target.value as MetricName)}
                            className={select}
                        >
                            {Object.entries(metrics).map(([value, { name }]) => (
                                <option key={value} value={value}>
                                    {name}
                                </option>
                            ))}
                        </select>
                        <select
                            aria-label="Provider"
                            value={look.provider}
                            onChange={(event) => show({ provider: event.target.value })}
                            className={select}
                        >
                            <option value="">All providers</option>
                            {(providers ?? []).map((row) => (
                                <option key={row.group} value={row.group}>
                                    {label(row.group)}
                                </option>
                            ))}
                        </select>
                        <select
                            aria-label="How far back"
                            value={look.days}
                            onChange={(event) => show({ days: Number(event.target.value) })}
                            className={select}
                        >
                            {[7, 30, 90].map((days) => (
                                <option key={days} value={days}>
                                    Last {days} days
                                </option>
                            ))}
                        </select>
                    </span>
                </div>
                <DayChart days={days} length={look.days} metric={metric} />
            </Card>
            {providers && providers.length > 0 && (
                <Card flush>
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Provider</th>
                                <th>State</th>
                                <th className="text-right">Sent</th>
                                <th className="text-right max-sm:hidden">Bounces</th>
                                <th className="text-right">Complaints</th>
                            </tr>
                        </thead>
                        <tbody>
                            {providers.map((row) => {
                                const { tone, text } = worst(row.group, senders);

                                return (
                                    <tr key={row.group} className="tabular-nums">
                                        <td className="font-semibold">{label(row.group)}</td>
                                        <td>
                                            <Pill tone={tone}>{text}</Pill>
                                        </td>
                                        <td className="text-right">{number(row.sent)}</td>
                                        <td className="text-right max-sm:hidden">{written(row, 'hard_bounced')}</td>
                                        <td className="text-right">{written(row, 'complained')}</td>
                                    </tr>
                                );
                            })}
                        </tbody>
                    </table>
                </Card>
            )}
        </>
    );
}

const select = 'h-8 cursor-pointer rounded-control border border-line bg-surface px-2 text-ui font-semibold';
const severity: Tone[] = ['bad', 'warn', 'info', 'ok', 'neutral'];

/** How the provider takes the email of the sender it likes least. */
function worst(provider: string, senders: WarmUpSender[]) {
    const states = senders
        .flatMap((sender) => sender.providers.filter((standing) => standing.provider === provider))
        .map(stateOf);

    return (
        states.sort((a, b) => severity.indexOf(a.tone) - severity.indexOf(b.tone))[0] ?? {
            tone: 'neutral' as const,
            text: 'Too little email to tell',
        }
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
    const { limit, of } = metrics[metric];
    const highest = Math.max(...rows.map((row) => valueOf(row, metric)));
    if (days.length === 0) {
        return (
            <p className="m-0 grid h-52 place-items-center px-3.5 text-center text-ui text-ink-muted">
                Nothing sent in the last {length} days.
            </p>
        );
    }
    const top = niceTop(Math.max(highest, limit?.at ?? 0) * (limit ? 1.05 : 1), Boolean(of));
    const x = (index: number) => ((index + 0.5) / length) * 100;
    const y = (value: number) => 100 - (value / top) * 100;
    const grid = [0, top / 3, (top / 3) * 2, top];
    const shown = hovered === null ? null : rows[hovered];
    const scale = (value: number) => (of ? `${Number((value * 100).toFixed(2))}%` : number(value));

    return (
        <figure className="m-0 px-3.5 pt-3 pb-3" onMouseLeave={() => setHovered(null)}>
            <figcaption className="mb-2 h-5 text-xs text-ink-muted">
                {shown && (
                    <>
                        <b className="text-ink tabular-nums">{written(shown, metric)}</b> on {dateDay(shown.group)}
                        {of && ` · ${number(shown[metric])} of ${number(shown[of])}`}
                    </>
                )}
            </figcaption>
            <div className="flex gap-2">
                <div className="relative h-44 w-10 flex-none text-right text-xs text-ink-muted tabular-nums">
                    {grid.map((value) => (
                        <span key={value} className="absolute right-0 -translate-y-1/2" style={{ top: `${y(value)}%` }}>
                            {scale(value)}
                        </span>
                    ))}
                </div>
                <div className="relative h-44 min-w-0 flex-1">
                    <svg
                        viewBox="0 0 100 100"
                        preserveAspectRatio="none"
                        aria-hidden
                        className="absolute inset-0 size-full overflow-visible"
                    >
                        {grid.map((value) => (
                            <line
                                key={value}
                                x1="0"
                                x2="100"
                                y1={y(value)}
                                y2={y(value)}
                                className="stroke-divider"
                                vectorEffect="non-scaling-stroke"
                            />
                        ))}
                        {limit && (
                            <line
                                x1="0"
                                x2="100"
                                y1={y(limit.at)}
                                y2={y(limit.at)}
                                className="stroke-bad"
                                strokeDasharray="5 4"
                                vectorEffect="non-scaling-stroke"
                            />
                        )}
                        {hovered !== null && (
                            <line
                                x1={x(hovered)}
                                x2={x(hovered)}
                                y1="0"
                                y2="100"
                                className="stroke-line"
                                vectorEffect="non-scaling-stroke"
                            />
                        )}
                        <polyline
                            points={rows.map((row, index) => `${x(index)},${y(valueOf(row, metric))}`).join(' ')}
                            fill="none"
                            strokeWidth="2"
                            strokeLinejoin="round"
                            className="stroke-primary"
                            vectorEffect="non-scaling-stroke"
                        />
                    </svg>
                    {limit && (
                        <span
                            className="absolute right-0 bg-surface pl-1.5 text-xs text-bad"
                            style={{ top: `calc(${y(limit.at)}% + 4px)` }}
                        >
                            {limit.name}
                        </span>
                    )}
                    {shown && hovered !== null && (
                        <span
                            className="absolute size-2 -translate-1/2 rounded-full bg-primary ring-2 ring-surface"
                            style={{ left: `${x(hovered)}%`, top: `${y(valueOf(shown, metric))}%` }}
                        />
                    )}
                    <div className="absolute inset-0 flex">
                        {rows.map((row, index) => (
                            <button
                                key={row.group}
                                type="button"
                                aria-label={`${dateDay(row.group)}: ${written(row, metric)}`}
                                onMouseEnter={() => setHovered(index)}
                                onFocus={() => setHovered(index)}
                                onBlur={() => setHovered(null)}
                                className="min-w-0 flex-1 border-0 bg-transparent p-0 outline-none"
                            />
                        ))}
                    </div>
                </div>
            </div>
            <div className="mt-2 ml-12 flex justify-between text-xs text-ink-muted">
                {[0, Math.floor(length / 2), length - 1].map((index) => (
                    <span key={index}>{dateDay(rows[index].group)}</span>
                ))}
            </div>
        </figure>
    );
}

/** The end of the axis: a round number, so that a third of it reads well too. */
function niceTop(value: number, share: boolean) {
    const least = share ? 0.003 : 3;
    const size = 10 ** Math.floor(Math.log10(Math.max(value, least) / 3));
    const third = [1, 2, 5, 10].map((step) => step * size).find((step) => step * 3 >= Math.max(value, least) * 0.95);

    return (third ?? 10 * size) * 3;
}
