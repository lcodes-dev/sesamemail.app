export function Question({ title, lead }: { title: string; lead: string }) {
    return (
        <div>
            <h3 className="m-0 font-display text-xl leading-tight font-extrabold tracking-[-0.02em]">{title}</h3>
            <p className="mt-1.5 mb-0 text-ink-muted">{lead}</p>
        </div>
    );
}

export function Choice({
    selected,
    onSelect,
    title,
    detail,
}: {
    selected: boolean;
    onSelect: () => void;
    title: string;
    detail: string;
}) {
    return (
        <button
            type="button"
            aria-pressed={selected}
            onClick={onSelect}
            className="flex cursor-pointer items-start gap-2.5 rounded-[10px] border border-line bg-surface px-3 py-2.5 text-left text-ink aria-pressed:border-ink aria-pressed:shadow-[inset_0_0_0_1px_var(--color-ink)]"
        >
            <span
                className={`mt-0.5 size-3.5 flex-none rounded-full ${selected ? 'border-4 border-ink' : 'border-[1.5px] border-ink-muted'}`}
            />
            <span>
                <b className="block font-semibold">{title}</b>
                <span className="text-[12.5px] text-ink-muted">{detail}</span>
            </span>
        </button>
    );
}
