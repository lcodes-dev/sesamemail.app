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
                    <h1 className="m-0 flex items-center gap-[9px]">
                        <span className="seed h-[18px] w-[13px] flex-none -rotate-[24deg] bg-(--section) shadow-[inset_-2px_-2px_0_rgba(46,32,37,.12)] dark:shadow-none" />
                        {title}
                    </h1>
                    {badge}
                </div>
                {description && (
                    <p className="mt-px mb-0 max-w-[680px] pl-[22px] text-[13px] text-ink-muted">{description}</p>
                )}
            </div>
            {actions && <div className="flex gap-2">{actions}</div>}
        </div>
    );
}
