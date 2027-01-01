export interface RadioCardOption<T extends string> {
    value: T;
    title: React.ReactNode;
    description?: React.ReactNode;
    /** Right-aligned status or detail shown beside the title. */
    trailing?: React.ReactNode;
    disabled?: boolean;
}

export default function RadioCards<T extends string>({
    name,
    options,
    value,
    onChange,
}: {
    name: string;
    options: RadioCardOption<T>[];
    value: T | null;
    onChange: (value: T) => void;
}) {
    return (
        <div className="flex flex-col gap-2">
            {options.map((option) => (
                <label
                    key={option.value}
                    className={`flex items-start gap-3 rounded-control border border-line bg-surface px-3 py-2.5 ${
                        option.disabled
                            ? 'cursor-not-allowed opacity-60'
                            : 'cursor-pointer has-checked:border-primary has-checked:bg-warn-bg'
                    }`}
                >
                    <input
                        type="radio"
                        name={name}
                        className="mt-1 accent-ink"
                        checked={option.value === value}
                        disabled={option.disabled}
                        onChange={() => onChange(option.value)}
                    />
                    <span className="min-w-0 flex-1">
                        <span className="flex items-start gap-2">
                            <b className="block min-w-0 flex-1 text-ui font-semibold">{option.title}</b>
                            {option.trailing && <span className="flex-none">{option.trailing}</span>}
                        </span>
                        {option.description && (
                            <span className="mt-0.5 block text-ui text-ink-muted">{option.description}</span>
                        )}
                    </span>
                </label>
            ))}
        </div>
    );
}
