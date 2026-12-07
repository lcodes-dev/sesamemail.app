export default function ProgressBar({ percent, striped = false }: { percent: number; striped?: boolean }) {
    return (
        <div className="h-2 overflow-hidden rounded-full bg-fill">
            <div
                className={`h-full rounded-full bg-primary ${striped ? 'bg-[repeating-linear-gradient(45deg,transparent_0_6px,rgba(255,255,255,.35)_6px_12px)]' : ''}`}
                style={{ width: `${Math.max(percent, 1)}%` }}
            />
        </div>
    );
}
