import Pill from '@/components/ui/Pill';
import type { Identity } from '@/types';

const labels = {
    pending: 'Pending',
    verifying: 'Verifying',
    verified: 'Verified',
    failed: 'Failed',
};

export default function IdentityStatus({ status, found = false }: { status: Identity['status']; found?: boolean }) {
    if (found && status !== 'verified' && status !== 'failed') {
        return <Pill tone="neutral">Waiting for AWS</Pill>;
    }

    return <Pill status={status === 'verifying' ? 'pending' : status}>{labels[status]}</Pill>;
}
