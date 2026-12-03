import CopyField from '@/components/CopyField';
import Pill from '@/components/Pill';

export interface DnsRecord {
    id: string;
    record_type: 'CNAME' | 'MX' | 'TXT';
    purpose: string;
    host: string;
    value: string;
    priority: number | null;
    status: string;
}

export default function RecordTable({ records }: { records: DnsRecord[] }) {
    return (
        <div className="overflow-x-auto rounded-[10px] border border-line bg-surface">
            <div className="grid min-w-[720px] grid-cols-[62px_90px_minmax(0,1fr)_minmax(0,1.4fr)_90px] gap-2.5 border-b border-line px-3 py-2 text-xs font-medium text-ink-muted">
                <span>Type</span>
                <span>Purpose</span>
                <span>Host</span>
                <span>Value</span>
                <span>Status</span>
            </div>
            {records.map((record) => (
                <div
                    key={record.id}
                    className="grid min-w-[720px] grid-cols-[62px_90px_minmax(0,1fr)_minmax(0,1.4fr)_90px] items-center gap-2.5 border-b border-divider px-3 py-2 text-xs last:border-b-0"
                >
                    <span className="font-mono font-medium">{record.record_type}</span>
                    <span className="text-ink-muted">{record.purpose}</span>
                    <CopyField value={record.host} />
                    <CopyField value={record.priority === null ? record.value : `${record.priority} ${record.value}`} />
                    <span>
                        <Pill status={record.status}>{record.status}</Pill>
                    </span>
                </div>
            ))}
        </div>
    );
}
