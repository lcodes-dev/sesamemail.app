import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink, buttonClass } from '@/components/Button';
import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import RegionStatus from '@/components/RegionStatus';
import RequestProductionAccess from '@/components/RequestProductionAccess';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { AwsConnection, ConnectionRegion } from '@/types';

interface Props {
    connection: AwsConnection | null;
    external_id: string | null;
    regions: ConnectionRegion[];
    can_request: boolean;
}

const modes = {
    assume_role: 'IAM role',
    static: 'Access keys',
    workload: "This server's credentials",
};

const wiring = {
    pending: { status: 'checking', label: 'Setting up' },
    ready: { status: 'active', label: 'Ready' },
    failed: { status: 'failed', label: 'Failed' },
} as const;

const connectionPills = {
    pending: { status: 'checking', label: 'Checking' },
    ready: { status: 'active', label: 'Connected' },
    degraded: { status: 'pending', label: 'Degraded' },
    failed: { status: 'failed', label: 'Failed' },
} as const;

export default function Aws({ connection, external_id, regions, can_request }: Props) {
    const { base } = useWorkspace();
    const [requesting, setRequesting] = useState<string | null>(null);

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
            <PageHeader
                title="AWS connection"
                badge={<Pill status={pill.status}>{pill.label}</Pill>}
                description={
                    connection.last_verified_at
                        ? `Last verified ${dateTime(connection.last_verified_at)}`
                        : 'Not verified yet'
                }
                actions={
                    <>
                        <ButtonLink href={`${base}/aws-connections/create`} variant="secondary">
                            Change credentials or regions
                        </ButtonLink>
                        <Button onClick={retest}>Re-test connection</Button>
                    </>
                }
            />

            {connection.last_error && (
                <div className="mb-4 rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">
                    {connection.last_error}
                </div>
            )}

            <div className="flex flex-col gap-3">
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
                                    {['Region', 'Access', 'Sent · 24 h', 'Event delivery', 'Queue', 'Last event'].map(
                                        (heading) => (
                                            <th key={heading} className="border-b border-divider pr-4 pb-2 font-medium">
                                                {heading}
                                            </th>
                                        ),
                                    )}
                                </tr>
                            </thead>
                            <tbody>
                                {regions.map((region) => (
                                    <tr key={region.id} className="align-top">
                                        <td className="border-b border-divider py-2.5 pr-4 font-mono text-xs">
                                            {region.region}
                                        </td>
                                        <td className="border-b border-divider py-2.5 pr-4">
                                            <RegionStatus status={region.status} />
                                            {region.status === 'sandbox' && can_request && (
                                                <button
                                                    type="button"
                                                    onClick={() => setRequesting(region.region)}
                                                    className="mt-1 block cursor-pointer border-0 bg-transparent p-0 text-xs font-semibold text-accent"
                                                >
                                                    Request production access
                                                </button>
                                            )}
                                            {region.status === 'review' && (
                                                <p className="mt-1 mb-0 text-xs text-info">
                                                    AWS is reviewing{region.pa_case_id && ` case ${region.pa_case_id}`}
                                                </p>
                                            )}
                                            {region.pa_review_status === 'denied' && (
                                                <p className="mt-1 mb-0 text-xs text-bad">
                                                    AWS turned the last request down
                                                </p>
                                            )}
                                        </td>
                                        <td className="border-b border-divider py-2.5 pr-4 text-xs tabular-nums">
                                            {number(region.sent_24h)} of {number(region.max_24h)}
                                            <span className="block text-ink-muted">{region.max_rate} / s</span>
                                        </td>
                                        <td className="border-b border-divider py-2.5 pr-4">
                                            <Pill status={wiring[region.wiring_status].status}>
                                                {wiring[region.wiring_status].label}
                                            </Pill>
                                            {region.wiring_error && (
                                                <p className="mt-1 text-xs text-bad">{region.wiring_error}</p>
                                            )}
                                        </td>
                                        <td className="max-w-[260px] border-b border-divider py-2.5 pr-4 font-mono text-xs break-all text-ink-muted">
                                            {region.queue_url ?? '—'}
                                        </td>
                                        <td className="border-b border-divider py-2.5 pr-4 text-xs text-ink-muted">
                                            {region.last_event_at ? dateTime(region.last_event_at) : 'None yet'}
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
            {requesting && (
                <RequestProductionAccess region={requesting} base={base} onClose={() => setRequesting(null)} />
            )}
        </AppLayout>
    );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="grid grid-cols-[140px_1fr] items-center gap-3">
            <dt className="text-ink-muted">{label}</dt>
            <dd className="m-0 min-w-0 font-mono text-xs break-all">{children}</dd>
        </div>
    );
}
