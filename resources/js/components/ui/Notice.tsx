import { buttonClass } from '@/components/ui/Button';
import Icon, { type IconName } from '@/components/ui/Icon';
import type { Tone } from '@/components/ui/Pill';

const tones: Record<Tone, string> = {
    warn: 'bg-warn-bg text-ink',
    bad: 'bg-bad-bg text-bad',
    info: 'bg-info-bg text-ink',
    ok: 'bg-ok-bg text-ok',
    neutral: 'bg-fill text-ink',
};

const iconTones: Record<Tone, string> = {
    warn: 'text-warn',
    bad: 'text-bad',
    info: 'text-info',
    ok: 'text-ok',
    neutral: 'text-ink-muted',
};

export default function Notice({
    tone = 'neutral',
    icon,
    action,
    className = '',
    children,
}: {
    tone?: Tone;
    icon?: IconName;
    action?: React.ReactNode;
    className?: string;
    children: React.ReactNode;
}) {
    return (
        <div
            role={tone === 'bad' ? 'alert' : undefined}
            className={`flex flex-wrap items-center gap-x-3 gap-y-2 rounded-control px-3.5 py-2.5 text-ui ${tones[tone]} ${className}`}
        >
            {icon && <Icon name={icon} className={`size-4 flex-none ${iconTones[tone]}`} />}
            <div className="min-w-0 flex-1">{children}</div>
            {action && <div className="ml-auto shrink-0">{action}</div>}
        </div>
    );
}

/** Shared AWS stack permission update callout used when a workspace's CloudFormation stack needs newer permissions. */
export function UpdatePermissionsNotice({
    url,
    title,
    children,
    actionLabel = 'Update permissions ↗',
    variant = 'secondary',
    size = 'md',
    stacked = false,
    className = '',
}: {
    url: string;
    title?: string;
    children: React.ReactNode;
    actionLabel?: string;
    variant?: 'primary' | 'secondary';
    size?: 'md' | 'sm';
    stacked?: boolean;
    className?: string;
}) {
    const link = (
        <a href={url} target="_blank" rel="noopener noreferrer" className={buttonClass(variant, size)}>
            {actionLabel}
        </a>
    );

    if (stacked) {
        return (
            <Notice tone="warn" className={className}>
                <div className="flex flex-col gap-2.5">
                    <p className="m-0">
                        {title && <b className="mr-1">{title}</b>}
                        {children}
                    </p>
                    <span>{link}</span>
                </div>
            </Notice>
        );
    }

    return (
        <Notice tone="warn" action={link} className={className}>
            {title && <b className="mr-1">{title}</b>}
            {children}
        </Notice>
    );
}
