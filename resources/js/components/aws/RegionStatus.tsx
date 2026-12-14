import Pill from '@/components/ui/Pill';
import type { ConnectionRegion } from '@/types';

const labels = {
    enabling: 'Enabling…',
    sandbox: 'Sandbox',
    review: 'Under review',
    production: 'Production',
    failed: 'Failed',
};

export default function RegionStatus({ status }: { status: ConnectionRegion['status'] }) {
    return <Pill status={status}>{labels[status]}</Pill>;
}
