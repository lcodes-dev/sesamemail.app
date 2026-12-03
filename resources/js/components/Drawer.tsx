import { useEffect } from 'react';

interface Props {
    title: string;
    description?: React.ReactNode;
    badge?: React.ReactNode;
    onClose: () => void;
    footer?: React.ReactNode;
    children?: React.ReactNode;
}

export default function Drawer({ title, description, badge, onClose, footer, children }: Props) {
    useEffect(() => {
        const close = (event: KeyboardEvent) => event.key === 'Escape' && onClose();
        window.addEventListener('keydown', close);
        return () => window.removeEventListener('keydown', close);
    }, [onClose]);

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
