import { Link } from '@inertiajs/react';

import Icon, { type IconName } from '@/components/Icon';

export type Tone = 'bad' | 'warn' | 'info' | 'ok';

export interface Need {
    tone: Tone;
    title: string;
    detail: string;
    action?: { label: string; href: string; method?: 'delete' };
    icon?: IconName;
}

const dots: Record<Tone, string> = { bad: 'bg-bad', warn: 'bg-warn', info: 'bg-ink-muted', ok: 'bg-ok' };

export function NeedRow({ need }: { need: Need }) {
    const body = (
        <>
            {need.icon ? (
                <span
                    className="grid size-7 flex-none place-items-center rounded-full bg-(--section)"
                    style={{ '--section': `var(--section-${need.icon})` } as React.CSSProperties}
                >
                    <Icon name={need.icon} className="size-4" />
                </span>
            ) : (
                <span className={`size-2 flex-none rounded-full ${dots[need.tone]}`} />
            )}
            <span className="min-w-0">
                <b className="block font-semibold">{need.title}</b>
                <small className="block text-xs text-ink-muted">{need.detail}</small>
            </span>
            {need.action && (
                <span className="ml-auto rounded-full bg-fill px-2.5 py-[3px] text-[12.5px] font-semibold whitespace-nowrap group-hover:bg-ink group-hover:text-page">
                    {need.action.label} →
                </span>
            )}
        </>
    );
    const row = 'group flex min-h-11 items-center gap-2.5 border-b border-line px-3.5 py-2 text-ink last:border-b-0';

    return need.action ? (
        <Link
            href={need.action.href}
            method={need.action.method}
            as={need.action.method ? 'button' : 'a'}
            className={`${row} w-full cursor-pointer text-left no-underline hover:bg-fill hover:no-underline`}
        >
            {body}
        </Link>
    ) : (
        <div className={row}>{body}</div>
    );
}

export function Counted({ count, children }: { count: number; children: string }) {
    return (
        <>
            {children}
            {count > 0 && (
                <span className="rounded-full bg-[#2e2025] px-[7px] text-[11px] leading-[18px] font-semibold text-[#ffd760]">
                    {count}
                </span>
            )}
        </>
    );
}
