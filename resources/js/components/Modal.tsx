import { useEffect } from 'react';

interface Props {
    title: string;
    description?: React.ReactNode;
    onClose: () => void;
    footer?: React.ReactNode;
    children?: React.ReactNode;
}

export default function Modal({ title, description, onClose, footer, children }: Props) {
    useEffect(() => {
        const close = (event: KeyboardEvent) => event.key === 'Escape' && onClose();
        window.addEventListener('keydown', close);
        return () => window.removeEventListener('keydown', close);
    }, [onClose]);

    return (
        <div
            className="fixed inset-0 z-50 flex items-center justify-center bg-[rgba(23,25,28,.38)] p-5"
            onClick={onClose}
            role="presentation"
        >
            <div
                role="dialog"
                aria-modal="true"
                aria-label={title}
                className="max-h-[90vh] w-full max-w-[540px] overflow-auto rounded-xl bg-surface shadow-[0_24px_60px_rgba(0,0,0,.22)]"
                onClick={(event) => event.stopPropagation()}
            >
                <div className="px-6 pt-[22px] pb-1">
                    <div className="text-[17px] font-semibold tracking-[-0.015em]">{title}</div>
                    {description && <div className="mt-1 text-[13px] text-ink-muted">{description}</div>}
                </div>
                {children && <div className="flex flex-col gap-3.5 px-6 pt-4 pb-5">{children}</div>}
                {footer && (
                    <div className="flex justify-end gap-2 rounded-b-xl border-t border-divider bg-subtle px-6 py-3.5">
                        {footer}
                    </div>
                )}
            </div>
        </div>
    );
}
