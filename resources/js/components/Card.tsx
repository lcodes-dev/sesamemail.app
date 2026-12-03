interface Props {
    title?: React.ReactNode;
    description?: React.ReactNode;
    actions?: React.ReactNode;
    footer?: React.ReactNode;
    flush?: boolean;
    children?: React.ReactNode;
}

export default function Card({ title, description, actions, footer, flush = false, children }: Props) {
    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
            {(title || actions) && (
                <header className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line px-3.5 py-2.5">
                    {title && <h2 className="m-0 flex items-center gap-2 text-[14.5px]">{title}</h2>}
                    {description && <p className="m-0 text-[12.5px] text-ink-muted">{description}</p>}
                    {actions && <div className="ml-auto flex shrink-0 items-center gap-2">{actions}</div>}
                </header>
            )}
            {children && <div className={flush ? 'overflow-x-auto' : 'px-3.5 py-3.5'}>{children}</div>}
            {footer && (
                <footer className="flex justify-end gap-2 border-t border-line bg-subtle px-3.5 py-3">{footer}</footer>
            )}
        </section>
    );
}
