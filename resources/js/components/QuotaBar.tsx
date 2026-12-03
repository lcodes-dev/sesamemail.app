interface Props {
    label: string;
    used: number;
    max: number | null;
    note?: React.ReactNode;
}

const format = new Intl.NumberFormat('en');

export default function QuotaBar({ label, used, max, note }: Props) {
    const percent = max ? Math.min(100, (used / max) * 100) : 0;

    return (
        <div>
            <div className="mb-1.5 flex justify-between text-xs">
                <span className="text-ink-muted">{label}</span>
                <span className="font-medium tabular-nums">
                    {format.format(used)} / {max === null ? '—' : format.format(max)}
                </span>
            </div>
            <div className="h-[5px] overflow-hidden rounded-full bg-fill">
                <div className="h-full rounded-full bg-ink/75" style={{ width: `${percent}%` }} />
            </div>
            {note && <div className="mt-[5px] text-[11.5px] text-ink-muted">{note}</div>}
        </div>
    );
}
