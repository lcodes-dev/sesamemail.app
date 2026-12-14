import Pill from '@/components/ui/Pill';
import type { Identity } from '@/types';

const labels = {
    pending: 'Pending',
    verifying: 'Verifying',
    verified: 'Verified',
    failed: 'Failed',
};

export default function IdentityStatus({ status }: { status: Identity['status'] }) {
    return <Pill status={status === 'verifying' ? 'pending' : status}>{labels[status]}</Pill>;
}
