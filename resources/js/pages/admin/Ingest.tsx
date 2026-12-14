import IngestCard, { type DroppedEvents } from '@/components/aws/IngestCard';
import PageHeader from '@/components/ui/PageHeader';
import AdminLayout from '@/layouts/AdminLayout';
import type { RegionHealth } from '@/lib/ingest';

interface Props {
    regions: RegionHealth[];
    drops: DroppedEvents[];
    can_operate: boolean;
}

export default function Ingest({ regions, drops, can_operate }: Props) {
    return (
        <AdminLayout title="Event ingest">
            <PageHeader
                title="Event ingest"
                description="How SES deliveries, bounces and complaints come back from every connected AWS account."
            />

            <IngestCard
                regions={regions}
                drops={drops}
                canOperate={can_operate}
                replayUrl="/admin/dead-letter-replays"
            />
        </AdminLayout>
    );
}
