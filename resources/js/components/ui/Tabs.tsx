interface Props<T extends string> {
    options: readonly T[] | Partial<Record<T, string>>;
    value: T;
    onChange: (value: T) => void;
    fullWidth?: boolean;
}

export default function Tabs<T extends string>({ options, value, onChange, fullWidth = false }: Props<T>) {
    const entries = (Array.isArray(options) ? options.map((option) => [option, option]) : Object.entries(options)) as [
        T,
        string,
    ][];

    return (
        <span
            className={
                fullWidth ? 'flex w-full gap-1 rounded-control bg-fill p-1' : 'flex self-start rounded-lg bg-fill p-0.5'
            }
        >
            {entries.map(([option, label]) => (
                <button
                    key={option}
                    type="button"
                    aria-pressed={option === value}
                    onClick={() => onChange(option)}
                    className={`cursor-pointer border-0 font-semibold ${
                        fullWidth ? 'h-8 flex-1 rounded-lg text-ui' : 'rounded-md px-2.5 py-1 text-ui'
                    } ${option === value ? 'bg-surface text-ink shadow-card' : 'bg-transparent text-ink-muted'}`}
                >
                    {label}
                </button>
            ))}
        </span>
    );
}
