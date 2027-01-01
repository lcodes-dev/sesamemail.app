import { useEffect, useEffectEvent, useRef } from 'react';

import Button from '@/components/ui/Button';

interface ShellProps {
    title: string;
    /** A quiet line under the title, such as the step of a multi-step drawer. */
    subtitle?: React.ReactNode;
    badge?: React.ReactNode;
    onClose: () => void;
    children?: React.ReactNode;
}

function DrawerShell({ title, subtitle, badge, onClose, children }: ShellProps) {
    const dialog = useRef<HTMLElement>(null);
    const handleEscape = useEffectEvent((event: KeyboardEvent) => {
        // A drawer or dialog can open on top of another one; only the last closes.
        if (
            event.key === 'Escape' &&
            [...document.querySelectorAll('[role=dialog], [role=alertdialog]')].at(-1) === dialog.current
        ) {
            onClose();
        }
    });

    useEffect(() => {
        window.addEventListener('keydown', handleEscape);
        return () => window.removeEventListener('keydown', handleEscape);
    }, []);

    return (
        <div
            className="fixed inset-0 z-50 flex justify-end bg-[rgba(20,12,8,.4)]"
            onClick={onClose}
            role="presentation"
        >
            <aside
                ref={dialog}
                role="dialog"
                aria-modal="true"
                aria-label={title}
                className="flex h-full w-full max-w-[480px] animate-drawer flex-col overflow-hidden bg-page shadow-float sm:rounded-l-[18px]"
                onClick={(event) => event.stopPropagation()}
            >
                <header className="flex items-center gap-2.5 border-b border-line bg-surface px-4 py-3">
                    <span className="flex min-w-0 flex-col">
                        <span className="truncate font-display text-[15px] font-bold">{title}</span>
                        {subtitle && <span className="text-xs text-ink-muted">{subtitle}</span>}
                    </span>
                    {badge}
                    <button
                        type="button"
                        onClick={onClose}
                        aria-label="Close"
                        className="ml-auto grid size-9 cursor-pointer place-items-center rounded-lg text-xl text-ink-muted hover:bg-fill"
                    >
                        ×
                    </button>
                </header>
                {children}
            </aside>
        </div>
    );
}

interface Props extends ShellProps {
    description?: React.ReactNode;
    footer?: React.ReactNode;
}

export default function Drawer({ title, description, badge, onClose, footer, children }: Props) {
    return (
        <DrawerShell title={title} badge={badge} onClose={onClose}>
            <div className="flex flex-1 flex-col gap-3.5 overflow-auto p-4">
                {description && <p className="m-0 text-ink-muted">{description}</p>}
                {children}
            </div>
            {footer && (
                <footer className="flex items-center gap-2 border-t border-line bg-surface px-4 py-3 [&>:last-child]:ml-auto">
                    {footer}
                </footer>
            )}
        </DrawerShell>
    );
}

interface FormDrawerProps extends ShellProps {
    description?: React.ReactNode;
    onSubmit: () => void;
    submitLabel: React.ReactNode;
    submitting?: boolean;
    disabled?: boolean;
    /** Set to null to omit the Cancel button (e.g. when a footer note sits on the left instead). */
    cancelLabel?: string | null;
    /** What the Cancel button does instead of closing, such as going back a step. */
    onCancel?: () => void;
    note?: React.ReactNode;
    /** Extra content rendered above the Cancel / Submit button row inside the sticky footer. */
    footerTop?: React.ReactNode;
    /** A second action beside the primary submit button, such as saving a draft. */
    secondarySubmitLabel?: React.ReactNode;
    onSecondarySubmit?: () => void;
    secondaryDisabled?: boolean;
}

/** A drawer whose body and footer share one <form>, so pressing Enter submits reliably. */
export function FormDrawer({
    title,
    subtitle,
    description,
    badge,
    onClose,
    onSubmit,
    submitLabel,
    submitting = false,
    disabled = false,
    cancelLabel = 'Cancel',
    onCancel,
    note,
    footerTop,
    secondarySubmitLabel,
    onSecondarySubmit,
    secondaryDisabled = false,
    children,
}: FormDrawerProps) {
    const blocked = disabled || submitting;

    return (
        <DrawerShell title={title} subtitle={subtitle} badge={badge} onClose={onClose}>
            <form
                className="flex min-h-0 flex-1 flex-col"
                onSubmit={(event) => {
                    event.preventDefault();
                    if (!blocked) {
                        onSubmit();
                    }
                }}
            >
                <div className="flex flex-1 flex-col gap-3.5 overflow-auto p-4">
                    {description && <p className="m-0 text-ink-muted">{description}</p>}
                    {children}
                </div>
                <footer className="flex flex-col gap-3 border-t border-line bg-surface px-4 py-3">
                    {footerTop}
                    <div className="flex items-center gap-2">
                        {note && <span className="min-w-0 flex-1 text-ui text-ink-muted">{note}</span>}
                        {cancelLabel !== null && (
                            <Button variant="secondary" onClick={onCancel ?? onClose}>
                                {cancelLabel}
                            </Button>
                        )}
                        <span className={`flex gap-2 ${note && cancelLabel !== null ? '' : 'ml-auto'}`}>
                            {onSecondarySubmit && (
                                <Button
                                    type="button"
                                    variant="secondary"
                                    disabled={submitting || secondaryDisabled}
                                    onClick={onSecondarySubmit}
                                >
                                    {secondarySubmitLabel}
                                </Button>
                            )}
                            <Button type="submit" disabled={blocked}>
                                {submitLabel}
                            </Button>
                        </span>
                    </div>
                </footer>
            </form>
        </DrawerShell>
    );
}
