import Pill, { type Tone } from '@/components/ui/Pill';

const tones: Record<string, Tone> = {
    delivery: 'ok',
    open: 'info',
    click: 'info',
    delivery_delay: 'warn',
    bounce: 'bad',
    complaint: 'bad',
    reject: 'bad',
    rendering_failure: 'bad',
};

const labels: Record<string, string> = {
    send: 'Sent',
    delivery: 'Delivered',
    open: 'Opened',
    click: 'Clicked',
    bounce: 'Bounced',
    complaint: 'Complaint',
    reject: 'Rejected',
    delivery_delay: 'Delayed',
    rendering_failure: 'Render failed',
    subscription: 'Unsubscribed',
};

export function eventLabel(type: string) {
    return labels[type] ?? type;
}

const dots: Record<Tone, string> = {
    ok: 'bg-ok',
    info: 'bg-ink-muted',
    warn: 'bg-warn',
    bad: 'bg-bad',
    neutral: 'bg-ink-muted',
};

export function EventDot({ type }: { type: string }) {
    const tone = tones[type] ?? 'neutral';

    return (
        <span className={`inline-flex items-center gap-1.5 whitespace-nowrap ${tone === 'bad' ? 'text-bad' : ''}`}>
            <span className={`size-1.5 rounded-full ${dots[tone]}`} />
            {eventLabel(type)}
        </span>
    );
}

export default function EventPill({ type }: { type: string }) {
    return <Pill tone={tones[type] ?? 'neutral'}>{eventLabel(type)}</Pill>;
}
