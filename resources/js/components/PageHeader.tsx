interface Props {
    title: string;
    badge?: React.ReactNode;
    description?: React.ReactNode;
    actions?: React.ReactNode;
}

export default function PageHeader({ title, badge, description, actions }: Props) {
    return (
        <div className="mb-[22px] flex flex-wrap items-end justify-between gap-4">
            <div>
                <div className="flex items-center gap-2.5">
                    <h1 className="m-0">{title}</h1>
                    {badge}
                </div>
                {description && <p className="mt-1 max-w-[640px] text-ink-muted">{description}</p>}
            </div>
            {actions && <div className="flex gap-2">{actions}</div>}
        </div>
    );
}
