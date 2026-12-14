import type { AwsConnection, ConnectionRegion } from '@/types';

export const connectionPills: Record<AwsConnection['status'], { status: string; label: string }> = {
    pending: { status: 'checking', label: 'Checking' },
    ready: { status: 'active', label: 'Connected' },
    degraded: { status: 'pending', label: 'Degraded' },
    failed: { status: 'failed', label: 'Failed' },
};

export const credentialModes: Record<AwsConnection['credential_mode'], string> = {
    assume_role: 'IAM role',
    static: 'Access keys',
    workload: 'This server’s credentials',
};

export const wiringPills: Record<ConnectionRegion['wiring_status'], { status: string; label: string; dot: string }> = {
    pending: { status: 'checking', label: 'Setting up', dot: 'bg-primary' },
    ready: { status: 'active', label: 'Ready', dot: 'bg-ok' },
    failed: { status: 'failed', label: 'Failed', dot: 'bg-bad' },
};
