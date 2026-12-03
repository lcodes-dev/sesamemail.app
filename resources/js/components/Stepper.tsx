interface Props {
    steps: string[];
    current: number;
}

export default function Stepper({ steps, current }: Props) {
    return (
        <ol className="mb-7 flex flex-wrap gap-1.5">
            {steps.map((label, index) => {
                const done = index < current;
                const active = index === current;

                return (
                    <li key={label} className="flex min-w-[120px] flex-1 items-center gap-2">
                        <span
                            className={`grid size-[22px] flex-none place-items-center rounded-full border text-[11px] font-semibold ${
                                done || active
                                    ? 'border-primary bg-primary text-primary-ink'
                                    : 'border-line bg-surface text-ink-muted'
                            }`}
                        >
                            {done ? '✓' : index + 1}
                        </span>
                        <span
                            className={`text-[12.5px] font-medium whitespace-nowrap ${active || done ? 'text-ink' : 'text-ink-muted'}`}
                        >
                            {label}
                        </span>
                        <span className="h-px flex-1 bg-line" />
                    </li>
                );
            })}
        </ol>
    );
}
