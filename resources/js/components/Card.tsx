interface Props {
    title?: string;
    description?: React.ReactNode;
    actions?: React.ReactNode;
    footer?: React.ReactNode;
    children?: React.ReactNode;
}

export default function Card({ title, description, actions, footer, children }: Props) {
    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-[0_1px_2px_rgba(0,0,0,.04)]">
            {(title || actions) && (
                <header className="flex items-start justify-between gap-4 px-5 pt-[18px]">
                    <div>
                        {title && <h2 className="text-[15px] font-semibold tracking-[-0.015em]">{title}</h2>}
                        {description && <p className="mt-1 text-[13px] text-ink-muted">{description}</p>}
                    </div>
                    {actions && <div className="flex shrink-0 gap-2">{actions}</div>}
                </header>
            )}
            {children && <div className="px-5 py-[18px]">{children}</div>}
            {footer && (
                <footer className="flex justify-end gap-2 border-t border-divider bg-subtle px-5 py-3.5">
                    {footer}
                </footer>
            )}
        </section>
    );
}
