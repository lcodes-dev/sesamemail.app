import Pill from '@/components/Pill';
import type { Identity } from '@/types';

const labels = {
    pending: 'Pending',
    verifying: 'Checking DNS',
    verified: 'Verified',
    failed: 'Failed',
};

export default function IdentityStatus({ status }: { status: Identity['status'] }) {
    return <Pill status={status === 'verifying' ? 'pending' : status}>{labels[status]}</Pill>;
}
