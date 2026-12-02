import { usePage } from '@inertiajs/react';

import { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import Pill from '@/components/Pill';
import QuotaBar from '@/components/QuotaBar';
import AppLayout from '@/layouts/AppLayout';

interface Props {
    connection: {
        id: string;
        status: 'pending' | 'ready' | 'degraded' | 'failed';
        account_id: string | null;
        last_error: string | null;
    } | null;
    regions: {
        region: string;
        status: 'provisioning' | 'active' | 'review' | 'failed';
        access: 'enabling' | 'sandbox' | 'review' | 'production' | 'failed';
        max_24h: number;
        max_rate: number;
        sent_24h: number;
        error: string | null;
    }[];
    problems: string[];
}

const accessLabels = {
    enabling: 'Enabling…',
    sandbox: 'Sandbox',
    review: 'Under review',
    production: 'Production',
    failed: 'Failed',
};

const statusPills = {
    provisioning: { pill: 'checking', label: 'Setting up' },
    review: { pill: 'review', label: 'Under review' },
    failed: { pill: 'failed', label: 'Failed' },
} as const;

export default function Dashboard({ connection, regions, problems }: Props) {
    const { user, workspace } = usePage().props;

    if (!workspace) {
        return null;
    }

    const base = `/w/${workspace.slug}`;
    const log = connection && `${base}/aws-connections/${connection.id}`;
    const settingUp =
        problems.length === 0 && (regions.length === 0 || regions.some((region) => region.status === 'provisioning'));

    return (
        <AppLayout title="Dashboard">
            <div className="mb-[22px]">
                <h1 className="m-0">
                    {greeting()}, {user?.name.split(' ')[0]}
                </h1>
                <p className="mt-1 text-ink-muted">Nothing is sending yet.</p>
            </div>

            <div className="flex flex-col gap-4">
                {workspace.mode === 'tenant' ? (
                    <Card
                        title="Your sending is being set up"
                        description="Your workspace runs on the platform's SES account. You'll be able to add domains once provisioning finishes."
                    />
                ) : !connection ? (
                    <Card
                        title="Connect your AWS account"
                        description="Sesame provisions SES in your own account: identities, DKIM, configuration sets and event delivery. It takes a few minutes."
                        footer={<ButtonLink href={`${base}/aws-connections/create`}>Start onboarding</ButtonLink>}
                    />
                ) : connection.status === 'failed' ? (
                    <Card
                        title="Sesame couldn't verify your AWS access"
                        description={connection.last_error ?? 'Check the role or keys and try again.'}
                        footer={
                            <>
                                <ButtonLink href={log ?? base} variant="secondary">
                                    View log
                                </ButtonLink>
                                <ButtonLink href={`${base}/aws-connections/create`}>Try again</ButtonLink>
                            </>
                        }
                    />
                ) : problems.length > 0 ? (
                    <Card
                        title="Some regions couldn't be set up"
                        description={problems.join(' · ')}
                        footer={
                            <>
                                <ButtonLink href={log ?? base} variant="secondary">
                                    View log
                                </ButtonLink>
                                <ButtonLink href={`${base}/aws-connections/create`}>Try again</ButtonLink>
                            </>
                        }
                    />
                ) : (
                    settingUp && (
                        <Card
                            title="Setting up SES in your account"
                            description="Sesame is creating event delivery and configuration sets in each region."
                            footer={
                                <ButtonLink href={log ?? base} variant="secondary">
                                    View progress
                                </ButtonLink>
                            }
                        />
                    )
                )}

                {regions.length > 0 && (
                    <div className="grid grid-cols-[repeat(auto-fill,minmax(300px,1fr))] gap-4">
                        {regions.map((region) => (
                            <Card
                                key={region.region}
                                title={region.region}
                                actions={
                                    region.status === 'active' ? (
                                        <Pill status={region.access}>{accessLabels[region.access]}</Pill>
                                    ) : (
                                        <Pill status={statusPills[region.status].pill}>
                                            {statusPills[region.status].label}
                                        </Pill>
                                    )
                                }
                            >
                                <div className="flex flex-col gap-3">
                                    <QuotaBar label="Sent · 24 h" used={region.sent_24h} max={region.max_24h} />
                                    <div className="flex justify-between text-xs">
                                        <span className="text-ink-muted">Max rate</span>
                                        <span className="font-medium tabular-nums">{region.max_rate} / s</span>
                                    </div>
                                    {region.error && <p className="text-[12.5px] text-bad">{region.error}</p>}
                                    {region.status === 'active' && region.access === 'sandbox' && (
                                        <p className="text-[12.5px] text-warn">
                                            Sandbox — you can only send to verified addresses.
                                        </p>
                                    )}
                                </div>
                            </Card>
                        ))}
                    </div>
                )}
            </div>
        </AppLayout>
    );
}

function greeting() {
    const hour = new Date().getHours();

    if (hour < 12) {
        return 'Good morning';
    }

    return hour < 18 ? 'Good afternoon' : 'Good evening';
}
