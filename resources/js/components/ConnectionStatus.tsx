import Pill from '@/components/Pill';
import type { AwsConnection } from '@/types';

const pills = {
    pending: { status: 'checking', label: 'Checking' },
    ready: { status: 'active', label: 'Connected' },
    degraded: { status: 'pending', label: 'Degraded' },
    failed: { status: 'failed', label: 'Failed' },
} as const;

export default function ConnectionStatus({ status }: { status: AwsConnection['status'] }) {
    return <Pill status={pills[status].status}>{pills[status].label}</Pill>;
}
