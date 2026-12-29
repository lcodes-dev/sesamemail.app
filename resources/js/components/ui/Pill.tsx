export type Tone = 'ok' | 'warn' | 'bad' | 'info' | 'neutral';

export const dotTones: Record<Tone, string> = {
    ok: 'bg-ok',
    warn: 'bg-warn',
    bad: 'bg-bad',
    info: 'bg-ink-muted',
    neutral: 'bg-ink-muted',
};

const tones: Record<Tone, string> = {
    ok: 'bg-ok-bg text-ok',
    warn: 'bg-warn-bg text-warn',
    bad: 'bg-bad-bg text-bad',
    info: 'bg-info-bg text-info',
    neutral: 'bg-neutral-bg text-neutral',
};

const statusTones: Record<string, Tone> = {
    verified: 'ok',
    production: 'ok',
    active: 'ok',
    delivered: 'ok',
    subscribed: 'ok',
    completed: 'ok',
    done: 'ok',
    sent: 'ok',
    pending: 'warn',
    sandbox: 'warn',
    paused: 'warn',
    checking: 'info',
    review: 'info',
    running: 'info',
    sending: 'info',
    open: 'info',
    click: 'info',
    draft: 'info',
    scheduled: 'info',
    queued: 'info',
    bounced: 'bad',
    complaint: 'bad',
    complained: 'bad',
    failed: 'bad',
    cancelled: 'bad',
    uncertain: 'warn',
};

function toneFor(status: string): Tone {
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
            className={`inline-flex h-5 items-center gap-[5px] rounded-full px-[7px] text-[11.5px] font-semibold whitespace-nowrap ${tones[resolved]}`}
        >
            <span className="seed h-[7px] w-[5px] bg-current opacity-80" />
            {children}
        </span>
    );
}
