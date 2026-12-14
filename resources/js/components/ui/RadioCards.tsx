export interface RadioCardOption<T extends string> {
    value: T;
    title: React.ReactNode;
    description?: React.ReactNode;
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
                    className="flex cursor-pointer items-start gap-3 rounded-control border border-line bg-surface px-3 py-2.5 has-checked:border-primary has-checked:bg-warn-bg"
                >
                    <input
                        type="radio"
                        name={name}
                        className="mt-1 accent-ink"
                        checked={option.value === value}
                        onChange={() => onChange(option.value)}
                    />
                    <span className="min-w-0 flex-1">
                        <b className="block text-ui font-semibold">{option.title}</b>
                        {option.description && (
                            <span className="block text-ui text-ink-muted">{option.description}</span>
                        )}
                    </span>
                </label>
            ))}
        </div>
    );
}
