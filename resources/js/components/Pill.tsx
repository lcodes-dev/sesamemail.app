export type Tone = 'ok' | 'warn' | 'bad' | 'info' | 'neutral';

const tones: Record<Tone, string> = {
    ok: 'bg-ok-bg text-ok',
    warn: 'bg-warn-bg text-warn',
    bad: 'bg-bad-bg text-bad',
    info: 'bg-info-bg text-info',
    neutral: 'bg-neutral-bg text-neutral',
};

const dots: Record<Tone, string> = {
    ok: 'bg-ok-dot',
    warn: 'bg-warn-dot',
    bad: 'bg-bad-dot',
    info: 'bg-info-dot',
    neutral: 'bg-neutral-dot',
};

const statusTones: Record<string, Tone> = {
    verified: 'ok',
    production: 'ok',
    active: 'ok',
    delivered: 'ok',
    healthy: 'ok',
    subscribed: 'ok',
    pending: 'warn',
    sandbox: 'warn',
    paused: 'warn',
    invited: 'warn',
    delay: 'warn',
    checking: 'info',
    review: 'info',
    sending: 'info',
    open: 'info',
    click: 'info',
    draft: 'info',
    bounced: 'bad',
    complaint: 'bad',
    failed: 'bad',
    suspended: 'bad',
    cancelled: 'bad',
};

export function toneFor(status: string): Tone {
    return statusTones[status] ?? 'neutral';
}

interface Props {
    tone?: Tone;
    status?: string;
    children: React.ReactNode;
}

export default function Pill({ tone, status, children }: Props) {
    const resolved = tone ?? toneFor(status ?? '');

    return (
        <span
            className={`inline-flex h-5 items-center gap-[5px] rounded-full px-[7px] text-[11.5px] font-medium whitespace-nowrap ${tones[resolved]}`}
        >
            <span className={`size-1.5 rounded-full ${dots[resolved]}`} />
            {children}
        </span>
    );
}
