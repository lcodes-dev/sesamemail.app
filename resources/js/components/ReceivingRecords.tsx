import CopyField from '@/components/CopyField';
import Pill from '@/components/Pill';
import type { DnsRecord } from '@/components/RecordTable';

/** The MX and DKIM records that point a domain's `in.` sub-domain at SES. */
export default function ReceivingRecords({ records }: { records: DnsRecord[] }) {
    const dkim = records.filter((record) => record.purpose === 'dkim');

    return (
        <div className="overflow-hidden rounded-[10px] border border-line bg-surface">
            {records.map((record) => (
                <div key={record.id} className="border-b border-line px-3 py-2.5 last:border-b-0">
                    <div className="mb-2 flex items-center gap-2 text-xs">
                        <code className="rounded bg-fill px-1.5 py-0.5 font-mono font-semibold">
                            {record.record_type}
                        </code>
                        <span className="text-ink-muted">
                            {record.purpose === 'dkim'
                                ? `Proves it’s you · ${dkim.indexOf(record) + 1} of ${dkim.length}`
                                : 'Receives the mail'}
                        </span>
                        <span className="ml-auto">
                            <Pill status={record.status}>{record.status === 'verified' ? 'Verified' : 'Waiting'}</Pill>
                        </span>
                    </div>
                    <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-x-2 gap-y-1.5 text-xs">
                        <span className="text-ink-muted">Name</span>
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
