export default function Switch({
    checked,
    onChange,
    label,
}: {
    checked: boolean;
    onChange: (checked: boolean) => void;
    label: string;
}) {
    return (
        <button
            type="button"
            role="switch"
            aria-checked={checked}
            aria-label={label}
            onClick={() => onChange(!checked)}
            className={`relative h-6 w-10 flex-none cursor-pointer rounded-full border-0 p-0 transition-colors ${checked ? 'bg-ink' : 'bg-field'}`}
        >
            <span
                className={`absolute top-0.5 left-0.5 size-5 rounded-full bg-surface shadow-card transition-transform ${checked ? 'translate-x-4' : ''}`}
            />
        </button>
    );
}
