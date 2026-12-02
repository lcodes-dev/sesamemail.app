export interface LogLine {
    id: string;
    label: string;
    status: 'running' | 'ok' | 'failed';
    detail?: string | null;
}

const marks = {
    ok: <span className="text-[oklch(0.78_0.14_155)]">✓</span>,
    failed: <span className="text-[oklch(0.72_0.17_25)]">✗</span>,
    running: <span className="animate-pulse text-panel-muted">●</span>,
};

export default function LogTerminal({ lines }: { lines: LogLine[] }) {
    return (
        <div className="min-h-[190px] rounded-card bg-panel px-[18px] py-4 font-mono text-[12.5px] leading-[1.9] text-panel-ink">
            {lines.map((line) => (
                <div key={line.id} className="flex gap-2.5">
                    {marks[line.status]}
                    <span>
                        {line.label}
                        {line.detail && <span className="text-panel-muted"> · {line.detail}</span>}
                    </span>
                </div>
            ))}
        </div>
    );
}
