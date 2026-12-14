import type { Priority } from '@/types';

const filled: Record<Priority, number> = { none: 0, low: 1, medium: 2, high: 3, urgent: 3 };

export default function PriorityBars({ priority }: { priority: Priority }) {
    if (priority === 'urgent') {
        return (
            <span
                title="Urgent"
                className="grid size-4 place-items-center rounded bg-bad text-[11px] leading-none font-extrabold text-page"
            >
                !
            </span>
        );
    }

    return (
        <span title={priority === 'none' ? 'No priority' : priority} className="flex h-3.5 items-end gap-0.5">
            {[0, 1, 2].map((bar) => (
                <span
                    key={bar}
                    className={`w-[3px] rounded-sm ${bar < filled[priority] ? 'bg-primary' : 'bg-field'}`}
                    style={{ height: `${5 + bar * 4}px` }}
                />
            ))}
        </span>
    );
}
