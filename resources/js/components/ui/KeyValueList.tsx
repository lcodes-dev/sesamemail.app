export interface KeyValueItem {
    label: string;
    value: React.ReactNode;
}

export default function KeyValueList({
    items,
    divided = false,
    mono = false,
    labelWidth = '140px',
    className = '',
}: {
    items: KeyValueItem[];
    divided?: boolean;
    mono?: boolean;
    labelWidth?: string;
    className?: string;
}) {
    return (
        <dl className={`m-0 flex flex-col text-ui ${divided ? '' : 'gap-2'} ${className}`}>
            {items.map((item) => (
                <div
                    key={item.label}
                    style={{ gridTemplateColumns: `${labelWidth} minmax(0, 1fr)` }}
                    className={`grid items-center gap-3 ${divided ? 'border-b border-divider px-3.5 py-2.5 last:border-b-0' : ''}`}
                >
                    <dt className="text-ink-muted">{item.label}</dt>
                    <dd className={`m-0 min-w-0 break-all ${mono ? 'font-mono text-xs' : ''}`}>{item.value}</dd>
                </div>
            ))}
        </dl>
    );
}
