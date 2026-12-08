import { useEffect } from 'react';

interface Props {
    title: string;
    lead?: React.ReactNode;
    onClose: () => void;
    footer: React.ReactNode;
    wide?: boolean;
    children?: React.ReactNode;
}

export default function Dialog({ title, lead, onClose, footer, wide = false, children }: Props) {
    useEffect(() => {
        const close = (event: KeyboardEvent) => event.key === 'Escape' && onClose();
        window.addEventListener('keydown', close);
        return () => window.removeEventListener('keydown', close);
    }, [onClose]);

    return (
        <div
            className="fixed inset-0 z-50 grid place-items-center bg-[rgba(20,12,8,.4)] p-4"
            onClick={onClose}
            role="presentation"
        >
            <section
                role="alertdialog"
                aria-modal="true"
                aria-label={title}
                className={`w-full ${wide ? 'max-w-[640px]' : 'max-w-[440px]'} overflow-hidden rounded-[14px] bg-surface shadow-float`}
                onClick={(event) => event.stopPropagation()}
            >
                <div className="flex flex-col gap-3 p-4">
                    <header>
                        <h2 className="m-0 font-display text-[17px] font-bold">{title}</h2>
                        {lead && <p className="mt-1 mb-0 text-[13px] text-ink-muted">{lead}</p>}
                    </header>
                    {children}
                </div>
                <footer className="flex items-center justify-between gap-2 border-t border-line bg-subtle px-4 py-3">
                    {footer}
                </footer>
            </section>
        </div>
    );
}
