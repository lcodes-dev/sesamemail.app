interface Props<T extends string> {
    options: readonly T[] | Record<T, string>;
    value: T;
    onChange: (value: T) => void;
}

export default function Tabs<T extends string>({ options, value, onChange }: Props<T>) {
    const entries = (Array.isArray(options) ? options.map((option) => [option, option]) : Object.entries(options)) as [
        T,
        string,
    ][];

    return (
        <span className="flex self-start rounded-lg bg-fill p-0.5">
            {entries.map(([option, label]) => (
                <button
                    key={option}
                    type="button"
                    onClick={() => onChange(option)}
                    className={`cursor-pointer rounded-md border-0 px-2.5 py-1 text-[12.5px] font-semibold ${option === value ? 'bg-surface text-ink shadow-card' : 'bg-transparent text-ink-muted'}`}
                >
                    {label}
                </button>
            ))}
        </span>
    );
}
