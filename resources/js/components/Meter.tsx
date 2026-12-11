/** A thin bar of how much of a quota is used; amber when the quota is a sandbox's. */
export default function Meter({ used, max, warn = false }: { used: number; max: number; warn?: boolean }) {
    const percent = max > 0 ? Math.min(100, (used / max) * 100) : 0;

    return (
        <div
            className="h-[5px] overflow-hidden rounded-full bg-fill"
            role="progressbar"
            aria-valuenow={used}
            aria-valuemin={0}
            aria-valuemax={max}
        >
            <div
                className={`h-full rounded-full ${warn ? 'bg-primary' : 'bg-ok'}`}
                style={{ width: `${Math.max(percent, used > 0 ? 2 : 0)}%` }}
            />
        </div>
    );
}
