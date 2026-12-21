import CopyField from '@/components/ui/CopyField';
import Pill from '@/components/ui/Pill';
import type { DnsRecord } from '@/types';

export default function RecordTable({ records }: { records: DnsRecord[] }) {
    return (
        <div className="overflow-hidden rounded-control border border-line bg-surface">
            {records.map((record) => (
                <div key={record.id} className="border-b border-line px-3 py-2.5 last:border-b-0">
                    <div className="mb-2 flex items-center gap-2 text-xs">
                        <code className="rounded bg-fill px-1.5 py-0.5 font-mono font-semibold">
                            {record.record_type}
                        </code>
                        <span className="font-medium text-ink-muted">{record.purpose}</span>
                        <span className="ml-auto">
                            <Pill status={record.status}>{record.status === 'verified' ? 'Verified' : 'Pending'}</Pill>
                        </span>
                    </div>
                    <div className="grid grid-cols-[44px_minmax(0,1fr)] items-center gap-x-2 gap-y-1.5 text-xs">
                        <span className="text-ink-muted">Host</span>
                        <CopyField value={record.host} />
                        <span className="text-ink-muted">Value</span>
                        <CopyField
                            value={record.priority === null ? record.value : `${record.priority} ${record.value}`}
                        />
                    </div>
                </div>
            ))}
        </div>
    );
}
