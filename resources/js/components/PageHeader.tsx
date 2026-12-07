interface Props {
    title: React.ReactNode;
    badge?: React.ReactNode;
    description?: React.ReactNode;
    actions?: React.ReactNode;
}

export default function PageHeader({ title, badge, description, actions }: Props) {
    return (
        <div className="mb-3.5 flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
                <div className="flex items-center gap-2.5">
                    <h1 className="m-0">{title}</h1>
                    {badge}
                </div>
                {description && <p className="mt-px mb-0 max-w-[680px] text-[13px] text-ink-muted">{description}</p>}
            </div>
            {actions && <div className="flex gap-2">{actions}</div>}
        </div>
    );
}
