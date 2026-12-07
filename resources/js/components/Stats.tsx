import type React from 'react';

export interface Metric {
    total: number;
    before: number;
    hourly: number[];
}

export interface Stats {
    sent: Metric;
    delivered: Metric;
    bounced: Metric;
    complained: Metric;
}

interface StatProps {
    label: string;
    value: string;
    change?: { text: string; good: boolean | null };
    series: number[];
    note?: string;
    children?: React.ReactNode;
}

export function Stat({ label, value, change, series, note, children }: StatProps) {
    return (
        <div className="flex flex-col gap-1 rounded-xl bg-fill px-3 pt-2.5 pb-2.5">
            <div className="flex text-xs text-ink-muted">
                {label}
                <span className="ml-auto">24 h</span>
            </div>
            <div className="flex items-baseline gap-1.5">
                <b className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.03em] tabular-nums">
                    {value}
                </b>
                {change && (
                    <span
                        className={`text-xs font-semibold ${change.good === null ? 'text-ink-muted' : change.good ? 'text-ok' : 'text-bad'}`}
                    >
                        {change.text}
                    </span>
                )}
            </div>
            <Sparkline values={series} />
            {children ?? <small className="text-[11.5px] text-ink-muted">{note ?? ' '}</small>}
        </div>
    );
}

function Sparkline({ values }: { values: number[] }) {
    const max = Math.max(...values, 0);
    if (max === 0) {
        return <div className="h-6" />;
    }
    const points = values.map((value, index) => `${(index / (values.length - 1)) * 100},${24 - (value / max) * 20}`);

    return (
        <svg viewBox="0 0 100 24" preserveAspectRatio="none" className="h-6 w-full text-ink-muted" aria-hidden>
            <polygon points={`0,24 ${points.join(' ')} 100,24`} className="fill-current opacity-15" />
            <polyline
                points={points.join(' ')}
                fill="none"
                stroke="currentColor"
                strokeWidth="1.2"
                vectorEffect="non-scaling-stroke"
            />
        </svg>
    );
}

/** How close a rate is to the level where AWS steps in. */
export function Limit({ rate, limit, label }: { rate: number; limit: number; label: string }) {
    const share = Math.min(1, rate / limit);

    return (
        <div className="flex items-center gap-2 text-[11.5px] text-ink-muted">
            <span className="h-1 w-12 flex-none overflow-hidden rounded-full bg-ink/10">
                <span
                    className={`block h-full rounded-full ${share >= 0.5 ? 'bg-bad' : 'bg-ok'}`}
                    style={{ width: `${Math.max(share * 100, 4)}%` }}
                />
            </span>
            {Math.round(share * 100)}% of AWS’s {label} limit
        </div>
    );
}

export function rate(count: number, of: number) {
    return of ? count / of : 0;
}

export function percent(count: number, of: number, digits = 1) {
    return of ? `${(rate(count, of) * 100).toFixed(digits)}%` : '—';
}

export function ratios(metric: Metric, of: Metric) {
    return metric.hourly.map((count, hour) => rate(count, of.hourly[hour]));
}

export function countChange({ total, before }: Metric): StatProps['change'] {
    if (!before) {
        return undefined;
    }
    const change = Math.round(((total - before) / before) * 100);

    return change === 0
        ? { text: 'No change', good: null }
        : { text: `${change > 0 ? '+' : ''}${change}%`, good: change > 0 };
}

/** The change in a rate, in percentage points; for bounces and complaints, lower is better. */
export function rateChange(metric: Metric, of: Metric, lowerIsBetter = false): StatProps['change'] {
    if (!of.total || !of.before) {
        return undefined;
    }
    const points = (rate(metric.total, of.total) - rate(metric.before, of.before)) * 100;
    if (Math.abs(points) < 0.005) {
        return { text: 'No change', good: null };
    }

    return lowerIsBetter
        ? { text: `${points > 0 ? '↑' : '↓'} ${Math.abs(points).toFixed(2)}%`, good: points < 0 }
        : { text: `${points > 0 ? '+' : '−'}${Math.abs(points).toFixed(1)}%`, good: points > 0 };
}
