import { Link } from '@inertiajs/react';

import Button, { buttonClass } from '@/components/ui/Button';
import { Counted } from '@/components/ui/primitives';
import Icon, { type IconName } from '@/components/ui/Icon';

export { Counted };

export type Tone = 'bad' | 'warn' | 'info' | 'ok';

export type NeedAction =
    | { label: string; href: string; method?: 'delete' | 'post'; primary?: boolean }
    | { label: string; onClick: () => void; primary?: boolean };

export interface Need {
    tone: Tone;
    title: string;
    detail: string;
    action?: NeedAction;
    icon?: IconName;
}

const dots: Record<Tone, string> = { bad: 'bg-bad', warn: 'bg-warn', info: 'bg-ink-muted', ok: 'bg-ok' };

/** With buttons, the action is a button that fixes the need there and then, instead of the whole row being a link. */
export function NeedRow({ need, buttons = false }: { need: Need; buttons?: boolean }) {
    if (buttons) {
        return <NeedWithButton need={need} />;
    }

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
                <span className="ml-auto rounded-full bg-fill px-2.5 py-[3px] text-ui font-semibold whitespace-nowrap group-hover:bg-ink group-hover:text-page">
                    {need.action.label} →
                </span>
            )}
        </>
    );
    const row = 'group flex min-h-11 items-center gap-2.5 border-b border-line px-3.5 py-2 text-ink last:border-b-0';

    if (!need.action) {
        return <div className={row}>{body}</div>;
    }

    if ('onClick' in need.action) {
        return (
            <button
                type="button"
                onClick={need.action.onClick}
                className={`${row} w-full cursor-pointer border-0 bg-transparent text-left hover:bg-fill`}
            >
                {body}
            </button>
        );
    }

    return (
        <Link
            href={need.action.href}
            method={need.action.method}
            as={need.action.method ? 'button' : 'a'}
            className={`${row} w-full cursor-pointer text-left no-underline hover:bg-fill hover:no-underline`}
        >
            {body}
        </Link>
    );
}

const tints: Record<Tone, string> = {
    bad: 'bg-bad-bg text-bad',
    warn: 'bg-warn-bg text-warn',
    info: 'bg-fill text-ink-muted',
    ok: 'bg-ok-bg text-ok',
};

function NeedWithButton({ need }: { need: Need }) {
    const variant = need.action?.primary ? 'primary' : 'secondary';

    return (
        <div className="flex items-center gap-3 border-b border-line px-3.5 py-3 last:border-b-0">
            <span
                className={`grid size-8 flex-none place-items-center rounded-full ${need.icon ? 'bg-(--section) text-bubble-ink' : tints[need.tone]}`}
                style={need.icon ? ({ '--section': `var(--section-${need.icon})` } as React.CSSProperties) : undefined}
            >
                <Icon name={need.icon ?? (need.tone === 'bad' ? 'spam' : 'clock')} className="size-4" />
            </span>
            <span className="min-w-0 flex-1">
                <b className="block text-ui font-semibold">{need.title}</b>
                <small className="block text-ui text-ink-muted">{need.detail}</small>
            </span>
            {need.action &&
                ('onClick' in need.action ? (
                    <Button variant={variant} size="sm" className="flex-none" onClick={need.action.onClick}>
                        {need.action.label}
                    </Button>
                ) : (
                    <Link
                        href={need.action.href}
                        method={need.action.method}
                        as={need.action.method ? 'button' : 'a'}
                        preserveScroll
                        className={`${buttonClass(variant, 'sm')} flex-none`}
                    >
                        {need.action.label}
                    </Link>
                ))}
        </div>
    );
}
