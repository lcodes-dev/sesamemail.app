import { useEffect, useEffectEvent } from 'react';

import Button from '@/components/ui/Button';

interface Props {
    title: string;
    description?: React.ReactNode;
    badge?: React.ReactNode;
    onClose: () => void;
    footer?: React.ReactNode;
    children?: React.ReactNode;
}

export default function Drawer({ title, description, badge, onClose, footer, children }: Props) {
    const handleEscape = useEffectEvent((event: KeyboardEvent) => {
        if (event.key === 'Escape') {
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
                role="dialog"
                aria-modal="true"
                aria-label={title}
                className="flex h-full w-full max-w-[480px] animate-drawer flex-col overflow-hidden bg-page shadow-float sm:rounded-l-[18px]"
                onClick={(event) => event.stopPropagation()}
            >
                <header className="flex items-center gap-2.5 border-b border-line bg-surface px-4 py-3">
                    <span className="truncate font-display text-[15px] font-bold">{title}</span>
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
                <div className="flex flex-1 flex-col gap-3.5 overflow-auto p-4">
                    {description && <p className="m-0 text-ink-muted">{description}</p>}
                    {children}
                </div>
                {footer && (
                    <footer className="flex items-center gap-2 border-t border-line bg-surface px-4 py-3 [&>:last-child]:ml-auto">
                        {footer}
                    </footer>
                )}
            </aside>
        </div>
    );
}

interface FormDrawerProps {
    title: string;
    description?: React.ReactNode;
    badge?: React.ReactNode;
    onClose: () => void;
    onSubmit: () => void;
    submitLabel: React.ReactNode;
    submitting?: boolean;
    disabled?: boolean;
    /** Set to null to omit the Cancel button (e.g. when a footer note sits on the left instead). */
    cancelLabel?: string | null;
    note?: React.ReactNode;
    /** Extra content rendered above the Cancel / Submit button row inside the sticky footer. */
    footerTop?: React.ReactNode;
    children?: React.ReactNode;
}

/** A drawer whose body and footer share one <form>, so pressing Enter submits reliably. */
export function FormDrawer({
    title,
    description,
    badge,
    onClose,
    onSubmit,
    submitLabel,
    submitting = false,
    disabled = false,
    cancelLabel = 'Cancel',
    note,
    footerTop,
    children,
}: FormDrawerProps) {
    const handleEscape = useEffectEvent((event: KeyboardEvent) => {
        if (event.key === 'Escape') {
            onClose();
        }
    });

    useEffect(() => {
        window.addEventListener('keydown', handleEscape);
        return () => window.removeEventListener('keydown', handleEscape);
    }, []);

    const blocked = disabled || submitting;

    return (
        <div
            className="fixed inset-0 z-50 flex justify-end bg-[rgba(20,12,8,.4)]"
            onClick={onClose}
            role="presentation"
        >
            <aside
                role="dialog"
                aria-modal="true"
                aria-label={title}
                className="flex h-full w-full max-w-[480px] animate-drawer flex-col overflow-hidden bg-page shadow-float sm:rounded-l-[18px]"
                onClick={(event) => event.stopPropagation()}
            >
                <header className="flex items-center gap-2.5 border-b border-line bg-surface px-4 py-3">
                    <span className="truncate font-display text-[15px] font-bold">{title}</span>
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
                                <Button variant="secondary" onClick={onClose}>
                                    {cancelLabel}
                                </Button>
                            )}
                            <Button
                                type="submit"
                                disabled={blocked}
                                className={note && cancelLabel !== null ? '' : 'ml-auto'}
                            >
                                {submitLabel}
                            </Button>
                        </div>
                    </footer>
                </form>
            </aside>
        </div>
    );
}
