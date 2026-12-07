import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import Menu from '@/components/Menu';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import ProgressBar from '@/components/ProgressBar';
import RadioCards from '@/components/RadioCards';
import RegionStatus from '@/components/RegionStatus';
import RequestProductionAccess, { type Draft } from '@/components/RequestProductionAccess';
import AppLayout from '@/layouts/AppLayout';
import { plans, subscriptionPills } from '@/lib/billing';
import { checked, day, number, regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { type InvitableRole, invitableRoles, roleNames } from '@/lib/roles';
import type { AwsConnection, Billing, ConnectionRegion, SharedProps, WorkspaceRole } from '@/types';

interface Member {
    id: string;
    name: string;
    email: string;
    role: WorkspaceRole;
    status: 'active' | 'invited';
    you: boolean;
}

interface Props {
    connection: AwsConnection | null;
    regions: ConnectionRegion[];
    available: string[];
    team: Member[];
    draft: Draft | null;
    billing: Billing | null;
    can_manage_aws: boolean;
    can_manage_team: boolean;
}

const access = {
    assume_role: 'IAM role',
    static: 'Access keys',
    workload: 'This server’s credentials',
};

const connectionPills = {
    pending: { status: 'checking', label: 'Checking' },
    ready: { status: 'active', label: 'Connected' },
    degraded: { status: 'pending', label: 'Degraded' },
    failed: { status: 'failed', label: 'Failed' },
} as const;

export default function Show({
    connection,
    regions,
    available,
    team,
    draft,
    billing,
    can_manage_aws,
    can_manage_team,
}: Props) {
    const { workspace } = usePage<SharedProps>().props;
    const { base } = useWorkspace();
    const [inviting, setInviting] = useState(false);
    const [enabling, setEnabling] = useState(false);
    const [requesting, setRequesting] = useState<string | null>(null);
    const byo = workspace?.mode === 'byo';

    return (
        <AppLayout title="Settings">
            <PageHeader
                title="Settings"
                description={`${workspace?.name} workspace · ${byo ? 'your own AWS account' : 'sending through Sesame'}`}
            />

            <div className="flex flex-col gap-3">
                <div className="grid gap-3 lg:grid-cols-2">
                    {byo ? (
                        <AwsCard connection={connection} canManage={can_manage_aws} />
                    ) : (
                        <Card
                            title="Sending limits"
                            description="Your daily quota per region, and requests for more."
                            footer={
                                <ButtonLink href={`${base}/sending-limits`} variant="secondary">
                                    View sending limits
                                </ButtonLink>
                            }
                        />
                    )}
                    <Card
                        title="Team"
                        actions={
                            can_manage_team && (
                                <Button variant="secondary" onClick={() => setInviting(true)}>
                                    Invite teammate
                                </Button>
                            )
                        }
                        flush
                    >
                        <ul className="m-0 list-none p-0">
                            {team.map((member) => (
                                <TeamRow key={member.id} member={member} canManage={can_manage_team} />
                            ))}
                        </ul>
                    </Card>
                </div>

                {billing && <BillingCard billing={billing} />}

                {connection && (
                    <Card
                        title="Regions and quotas"
                        actions={
                            can_manage_aws &&
                            available.length > 0 && (
                                <Button variant="secondary" onClick={() => setEnabling(true)}>
                                    Enable a region
                                </Button>
                            )
                        }
                        flush
                    >
                        <table className="w-full min-w-[640px] border-collapse text-[13px]">
                            <thead>
                                <tr className="bg-subtle text-left text-xs text-ink-muted">
                                    <th className="px-3.5 py-2 font-medium">Region</th>
                                    <th className="px-3.5 py-2 font-medium">Access</th>
                                    <th className="px-3.5 py-2 font-medium">Sent today</th>
                                    <th className="px-3.5 py-2 text-right font-medium">Max rate</th>
                                    <th aria-label="Actions" />
                                </tr>
                            </thead>
                            <tbody>
                                {regions.map((region) => (
                                    <tr key={region.id} className="border-t border-divider">
                                        <td className="px-3.5 py-2.5 font-mono text-xs">{region.region}</td>
                                        <td className="px-3.5 py-2.5">
                                            <RegionStatus status={region.status} />
                                        </td>
                                        <td className="w-[34%] px-3.5 py-2.5">
                                            <span className="font-mono text-xs tabular-nums">
                                                {number(region.sent_24h)} / {number(region.max_24h)}
                                            </span>
                                            <ProgressBar
                                                percent={region.max_24h ? (region.sent_24h / region.max_24h) * 100 : 0}
                                            />
                                        </td>
                                        <td className="px-3.5 py-2.5 text-right font-mono text-xs">
                                            {number(region.max_rate)}/s
                                        </td>
                                        <td className="px-3.5 py-2.5 text-right">
                                            {region.status === 'sandbox' && can_manage_aws && (
                                                <Button
                                                    variant="secondary"
                                                    onClick={() => setRequesting(region.region)}
                                                >
                                                    Request production access
                                                </Button>
                                            )}
                                            {region.status === 'review' && (
                                                <span className="text-xs text-info">AWS is reviewing</span>
                                            )}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                        <p className="m-0 border-t border-divider px-3.5 py-2.5 text-xs text-ink-muted">
                            Sandbox regions only send to verified addresses. Quotas reset at 00:00 UTC.
                        </p>
                    </Card>
                )}
            </div>

            {inviting && <InviteTeammate onClose={() => setInviting(false)} />}
            {enabling && connection && (
                <EnableRegion
                    account={connection.account_id}
                    available={available}
                    enabled={regions.map((region) => region.region)}
                    onClose={() => setEnabling(false)}
                />
            )}
            {requesting && draft && (
                <RequestProductionAccess
                    region={requesting}
                    base={base}
                    draft={draft}
                    onClose={() => setRequesting(null)}
                />
            )}
        </AppLayout>
    );
}

function AwsCard({ connection, canManage }: { connection: AwsConnection | null; canManage: boolean }) {
    const { base } = useWorkspace();

    if (!connection) {
        return (
            <Card
                title="AWS connection"
                description="Sesame sends through SES in your own AWS account."
                footer={canManage && <ButtonLink href={`${base}/aws-connections/create`}>Connect AWS</ButtonLink>}
            />
        );
    }

    const pill = connectionPills[connection.status];
    const role = connection.role_arn?.split('/').pop();

    return (
        <Card title="AWS connection" actions={<Pill status={pill.status}>{pill.label}</Pill>} flush>
            <dl className="m-0 text-[13.5px]">
                <Row label="Account">
                    <span className="font-mono text-[13px]">{connection.account_id ?? '—'}</span>
                </Row>
                <Row label="Access">
                    {access[connection.credential_mode]}
                    {role && ` ${role}`}
                </Row>
                <Row label="Checked">
                    {connection.last_verified_at ? checked(connection.last_verified_at) : 'Not yet'}
                </Row>
            </dl>
            {connection.last_error && <p className="m-0 px-3.5 pb-2 text-xs text-bad">{connection.last_error}</p>}
            {canManage && (
                <Link
                    href={`${base}/settings/aws`}
                    className="block border-t border-divider px-3.5 py-3 text-[13px] font-semibold text-accent"
                >
                    Change connection
                </Link>
            )}
        </Card>
    );
}

function BillingCard({ billing }: { billing: Billing }) {
    const { base } = useWorkspace();
    const [opening, setOpening] = useState(false);
    const { subscription, emails_this_period: emails, included_emails: included } = billing;
    const pill = subscription && subscriptionPills[subscription.status];
    const ending = subscription?.status === 'scheduled_cancel' || subscription?.status === 'canceled';
    const late = !!subscription?.past_due_since;
    const open = (path: string) =>
        router.post(`${base}/${path}`, {}, { onStart: () => setOpening(true), onFinish: () => setOpening(false) });

    return (
        <Card
            title="Billing"
            actions={pill && <Pill tone={pill.tone}>{pill.label}</Pill>}
            flush
            footer={
                <>
                    {!billing.can_send && !late && (
                        <Button onClick={() => open('checkouts')} disabled={opening}>
                            Subscribe
                        </Button>
                    )}
                    {subscription?.creem_customer_id && (
                        <Button variant="secondary" onClick={() => open('billing-portals')} disabled={opening}>
                            Manage billing
                        </Button>
                    )}
                </>
            }
        >
            <dl className="m-0 text-[13.5px]">
                <Row label="Plan">{plans[billing.plan]}</Row>
                {subscription?.current_period_end && (
                    <Row label={ending ? 'Ends' : 'Next charge'}>{day(subscription.current_period_end)}</Row>
                )}
                {emails !== null && (
                    <Row label="Emails this period">
                        <span className="font-mono text-xs tabular-nums">
                            {number(emails)} / {number(included)} included
                        </span>
                        <ProgressBar percent={Math.min(100, (emails / included) * 100)} />
                    </Row>
                )}
            </dl>
            {!subscription && (
                <p className="m-0 px-3.5 pb-3 text-xs text-ink-muted">
                    This workspace needs a subscription before it can send.
                </p>
            )}
            {late && (
                <p className="m-0 px-3.5 pb-3 text-xs text-bad">
                    A payment failed. Sending stops a week after it unless the card is updated.
                </p>
            )}
        </Card>
    );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="grid grid-cols-[140px_1fr] items-center gap-3 border-b border-divider px-3.5 py-2.5 last:border-b-0">
            <dt className="text-ink-muted">{label}</dt>
            <dd className="m-0 min-w-0 break-all">{children}</dd>
        </div>
    );
}

function TeamRow({ member, canManage }: { member: Member; canManage: boolean }) {
    const { base } = useWorkspace();
    const path = `${base}/memberships/${member.id}`;
    const editable = canManage && !member.you && member.role !== 'owner';
    const invited = member.status === 'invited';

    return (
        <li className="flex items-center gap-3 border-b border-divider px-3.5 py-2.5 last:border-b-0">
            <span className="min-w-0 flex-1">
                <b className="block truncate text-[13.5px]">{invited ? member.email : member.name}</b>
                {invited ? (
                    <span className="text-xs text-ink-muted">Invitation sent</span>
                ) : (
                    member.you && <span className="text-xs text-ink-muted">You</span>
                )}
            </span>
            <Pill tone="neutral">{roleNames[member.role]}</Pill>
            {editable && (
                <Menu
                    label={`Actions for ${member.email}`}
                    items={[
                        ...invitableRoles
                            .filter((role) => role.value !== member.role)
                            .map((role) => ({
                                label: `Make ${role.title.toLowerCase()}`,
                                onSelect: () => router.patch(path, { role: role.value }, { preserveScroll: true }),
                            })),
                        {
                            label: invited ? 'Cancel invitation' : 'Remove from team',
                            onSelect: () => router.delete(path, { preserveScroll: true }),
                            danger: true,
                        },
                    ]}
                />
            )}
        </li>
    );
}

function InviteTeammate({ onClose }: { onClose: () => void }) {
    const { workspace } = usePage<SharedProps>().props;
    const { base } = useWorkspace();
    const form = useForm<{ email: string; role: InvitableRole }>({ email: '', role: 'developer' });
    const submit = () => form.post(`${base}/memberships`, { onSuccess: onClose, preserveScroll: true });

    return (
        <Drawer
            title="Invite teammate"
            description={`They’ll get an email with a link to join ${workspace?.name}.`}
            onClose={onClose}
            footer={
                <div className="flex w-full items-center gap-2">
                    <span className="flex-1 text-xs text-ink-muted">You can change roles later.</span>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Send invite
                    </Button>
                </div>
            }
        >
            <Field
                label="Email address"
                type="email"
                autoFocus
                placeholder="name@company.com"
                value={form.data.email}
                onChange={(event) => form.setData('email', event.target.value)}
                error={form.errors.email}
                hint="The link expires after 7 days."
            />
            <div className="flex flex-col gap-1.5">
                <span className="text-[12.5px] font-semibold">Role</span>
                <RadioCards
                    name="role"
                    options={[...invitableRoles]}
                    value={form.data.role}
                    onChange={(role) => form.setData('role', role)}
                />
                {form.errors.role && <span className="text-xs text-bad">{form.errors.role}</span>}
            </div>
        </Drawer>
    );
}

function EnableRegion({
    account,
    available,
    enabled,
    onClose,
}: {
    account: string | null;
    available: string[];
    enabled: string[];
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useForm({ region: available[0] });
    const submit = () => form.post(`${base}/connection-regions`, { onSuccess: onClose, preserveScroll: true });

    return (
        <Drawer
            title="Enable a region"
            description={`Send from another AWS region${account ? ` in account ${account}` : ''}.`}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Enable region
                    </Button>
                </>
            }
        >
            <div className="flex flex-col gap-1.5">
                <span className="text-[12.5px] font-semibold">Region</span>
                <RadioCards
                    name="region"
                    options={available.map((region) => ({
                        value: region,
                        title: regionName(region),
                        description: <span className="font-mono">{region}</span>,
                    }))}
                    value={form.data.region}
                    onChange={(region) => form.setData('region', region)}
                />
                {form.errors.region && <span className="text-xs text-bad">{form.errors.region}</span>}
                <span className="text-xs text-ink-muted">
                    Already enabled: <span className="font-mono">{enabled.join(', ')}</span>
                </span>
            </div>
            <div className="rounded-[10px] bg-warn-bg px-3.5 py-3 text-[13px]">
                <b className="block">Starts in the SES sandbox</b>
                Up to 200 emails a day, to verified recipients only, until AWS grants production access. You can request
                it as soon as the region is on.
            </div>
        </Drawer>
    );
}
