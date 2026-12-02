import { router, usePage } from '@inertiajs/react';

import Button, { ButtonLink, buttonClass } from '@/components/Button';
import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import type { AwsConnection, ConnectionRegion } from '@/types';

interface Props {
    connection: AwsConnection | null;
    external_id: string | null;
    regions: ConnectionRegion[];
}

const modes = {
    assume_role: 'IAM role',
    static: 'Access keys',
    workload: "This server's credentials",
};

const connectionPills = {
    pending: { status: 'checking', label: 'Checking' },
    ready: { status: 'active', label: 'Connected' },
    degraded: { status: 'pending', label: 'Degraded' },
    failed: { status: 'failed', label: 'Failed' },
} as const;

const time = new Intl.DateTimeFormat('en', { dateStyle: 'medium', timeStyle: 'short' });

export default function Aws({ connection, external_id, regions }: Props) {
    const { workspace } = usePage().props;

    if (!workspace) {
        return null;
    }

    const base = `/w/${workspace.slug}`;

    if (!connection) {
        return (
            <AppLayout title="AWS connection">
                <Card
                    title="Connect your AWS account"
                    description="Sesame provisions SES in your own account: identities, DKIM, configuration sets and event delivery."
                    footer={<ButtonLink href={`${base}/aws-connections/create`}>Start onboarding</ButtonLink>}
                />
            </AppLayout>
        );
    }

    const retest = () => router.post(`${base}/aws-connections/${connection.id}/verifications`);
    const pill = connectionPills[connection.status];

    return (
        <AppLayout title="AWS connection">
            <div className="mb-[22px] flex flex-wrap items-end justify-between gap-4">
                <div>
                    <div className="flex items-center gap-2.5">
                        <h1 className="m-0">AWS connection</h1>
                        <Pill status={pill.status}>{pill.label}</Pill>
                    </div>
                    <p className="mt-1 text-ink-muted">
                        {connection.last_verified_at
                            ? `Last verified ${time.format(new Date(connection.last_verified_at))}`
                            : 'Not verified yet'}
                    </p>
                </div>
                <div className="flex gap-2">
                    <ButtonLink href={`${base}/aws-connections/create`} variant="secondary">
                        Change credentials or regions
                    </ButtonLink>
                    <Button onClick={retest}>Re-test connection</Button>
                </div>
            </div>

            {connection.last_error && (
                <div className="mb-4 rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">
                    {connection.last_error}
                </div>
            )}

            <div className="flex flex-col gap-4">
                <Card title="Account">
                    <dl className="m-0 flex flex-col gap-2.5 text-[13px]">
                        <Row label="AWS account">{connection.account_id ?? '—'}</Row>
                        <Row label="Credentials">{modes[connection.credential_mode]}</Row>
                        {connection.role_arn && <Row label="Role ARN">{connection.role_arn}</Row>}
                        {connection.access_key_id && <Row label="Access key ID">{connection.access_key_id}</Row>}
                        {external_id && (
                            <Row label="External ID">
                                <CopyField value={external_id} />
                            </Row>
                        )}
                    </dl>
                </Card>

                <Card
                    title="Regions & event delivery"
                    description="Each region sends SES events to an SNS topic and an SQS queue that Sesame reads."
                >
                    <div className="overflow-x-auto">
                        <table className="w-full min-w-[640px] border-collapse text-[13px]">
                            <thead>
                                <tr className="text-left text-xs text-ink-muted">
                                    {['Region', 'Access', 'Event delivery', 'Queue', 'Last event'].map((heading) => (
                                        <th key={heading} className="border-b border-divider pr-4 pb-2 font-medium">
                                            {heading}
                                        </th>
                                    ))}
                                </tr>
                            </thead>
                            <tbody>
                                {regions.map((region) => (
                                    <tr key={region.id} className="align-top">
                                        <td className="border-b border-divider py-2.5 pr-4 font-mono text-xs">
                                            {region.region}
                                        </td>
                                        <td className="border-b border-divider py-2.5 pr-4">
                                            <Pill status={region.status}>{region.status}</Pill>
                                        </td>
                                        <td className="border-b border-divider py-2.5 pr-4">
                                            <Pill
                                                status={
                                                    region.wiring_status === 'ready' ? 'active' : region.wiring_status
                                                }
                                            >
                                                {region.wiring_status}
                                            </Pill>
                                            {region.wiring_error && (
                                                <p className="mt-1 text-xs text-bad">{region.wiring_error}</p>
                                            )}
                                        </td>
                                        <td className="max-w-[260px] border-b border-divider py-2.5 pr-4 font-mono text-xs break-all text-ink-muted">
                                            {region.queue_url ?? '—'}
                                        </td>
                                        <td className="border-b border-divider py-2.5 pr-4 text-xs text-ink-muted">
                                            {region.last_event_at
                                                ? time.format(new Date(region.last_event_at))
                                                : 'None yet'}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </Card>

                <Card
                    title="IAM permissions"
                    description="The policy Sesame needs, and a CloudFormation template that creates a role with it."
                    footer={
                        <>
                            <a href="/aws/iam-policy.json" className={buttonClass('secondary')}>
                                Download IAM policy
                            </a>
                            {external_id && (
                                <a
                                    href={`/aws/cloudformation.yaml?external_id=${encodeURIComponent(external_id)}`}
                                    className={buttonClass('secondary')}
                                >
                                    Download CloudFormation template
                                </a>
                            )}
                        </>
                    }
                />
            </div>
        </AppLayout>
    );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="grid grid-cols-[140px_1fr] items-center gap-4">
            <dt className="text-ink-muted">{label}</dt>
            <dd className="m-0 min-w-0 font-mono text-xs break-all">{children}</dd>
        </div>
    );
}
