import RecordTable from '@/components/ui/RecordTable';
import type { DnsRecord } from '@/types';

/** The MX and DKIM records that point a domain's `in.` sub-domain at SES. */
export default function ReceivingRecords({ records }: { records: DnsRecord[] }) {
    const dkim = records.filter((record) => record.purpose === 'dkim');

    return (
        <RecordTable
            records={records.map((record) => ({
                ...record,
                purpose:
                    record.purpose === 'dkim'
                        ? `Proves it’s you · ${dkim.indexOf(record) + 1} of ${dkim.length}`
                        : 'Receives the mail',
            }))}
        />
    );
}
