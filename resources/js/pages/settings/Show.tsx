import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import BillingCard from '@/components/billing/BillingCard';
import Button, { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import EnableRegion from '@/components/aws/EnableRegion';
import Field from '@/components/ui/Field';
import KeyValueList from '@/components/ui/KeyValueList';
import Menu from '@/components/ui/Menu';
import { UpdatePermissionsNotice } from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import Switch from '@/components/ui/Switch';
import ProgressBar from '@/components/ui/ProgressBar';
import RadioCards from '@/components/ui/RadioCards';
import RegionStatus from '@/components/aws/RegionStatus';
import RequestProductionAccess, { type Draft } from '@/components/aws/RequestProductionAccess';
import AppLayout from '@/layouts/AppLayout';
import { connectionPills, credentialModes } from '@/lib/aws';
import { checked, longDay, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { type InvitableRole, invitableRoles, roleNames } from '@/lib/roles';
import type { AwsConnection, Billing, ConnectionRegion, WorkspaceRole } from '@/types';

interface Member {
    id: string;
    name: string;
    email: string;
    role: WorkspaceRole;
    status: 'active' | 'invited';
    you: boolean;
}

interface Account {
    name: string;
    email: string;
    marketing_consent_at: string | null;
}

interface Props {
    account: Account;
    connection: AwsConnection | null;
    receiving_update: { url: string; domain: string } | null;
    regions: ConnectionRegion[];
    available: string[];
    team: Member[];
    draft: Draft | null;
    billing: Billing | null;
    can_manage_aws: boolean;
    can_manage_team: boolean;
}

export default function Show({
    account,
    connection,
    regions,
    available,
    team,
    draft,
    billing,
    can_manage_aws,
    can_manage_team,
    receiving_update,
}: Props) {
    const { base, name } = useWorkspace();
    const [inviting, setInviting] = useState(false);
    const [enabling, setEnabling] = useState(false);
    const [requesting, setRequesting] = useState<string | null>(null);
    const activeOwners = team.filter((member) => member.role === 'owner' && member.status === 'active').length;

    return (
        <AppLayout title="Settings">
            <PageHeader title="Settings" description={`${name} workspace · your own AWS account`} />

            <div className="flex flex-col gap-3">
                <AccountCard account={account} />
                <div className="grid gap-3 lg:grid-cols-2">
                    <AwsCard connection={connection} canManage={can_manage_aws} receivingUpdate={receiving_update} />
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
                                <TeamRow
                                    key={member.id}
                                    member={member}
                                    canManage={can_manage_team}
                                    activeOwners={activeOwners}
                                />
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
                        <table className="data-table min-w-[640px] text-ui">
                            <thead>
                                <tr className="bg-subtle">
                                    <th>Region</th>
                                    <th>Access</th>
                                    <th>Sent today</th>
                                    <th className="text-right!">Max rate</th>
                                    <th aria-label="Actions" />
                                </tr>
                            </thead>
                            <tbody>
                                {regions.map((region) => (
                                    <tr key={region.id}>
                                        <td className="font-mono text-xs">{region.region}</td>
                                        <td>
                                            <RegionStatus status={region.status} />
                                        </td>
                                        <td className="w-[34%]">
                                            <span className="font-mono text-xs tabular-nums">
                                                {number(region.sent_24h)} / {number(region.max_24h)}
                                            </span>
                                            <ProgressBar
                                                percent={region.max_24h ? (region.sent_24h / region.max_24h) * 100 : 0}
                                            />
                                        </td>
                                        <td className="text-right font-mono text-xs">{number(region.max_rate)}/s</td>
                                        <td className="text-right">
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

function AwsCard({
    connection,
    canManage,
    receivingUpdate,
}: {
    connection: AwsConnection | null;
    canManage: boolean;
    receivingUpdate: Props['receiving_update'];
}) {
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
            <KeyValueList
                divided
                className="text-ui"
                items={[
                    {
                        label: 'Account',
                        value: <span className="font-mono text-ui">{connection.account_id ?? '—'}</span>,
                    },
                    {
                        label: 'Access',
                        value: `${credentialModes[connection.credential_mode]}${role ? ` ${role}` : ''}`,
                    },
                    {
                        label: 'Checked',
                        value: connection.last_verified_at ? checked(connection.last_verified_at) : 'Not yet',
                    },
                ]}
            />
            {connection.last_error && <p className="m-0 px-3.5 pb-2 text-xs text-bad">{connection.last_error}</p>}
            {receivingUpdate && (
                <UpdatePermissionsNotice
                    url={receivingUpdate.url}
                    title="Update the Sesame stack to receive email"
                    actionLabel="Update the Sesame stack in AWS ↗"
                    variant="primary"
                    size="sm"
                    stacked
                    className="mx-3.5 mb-3.5 border border-warn/30"
                >
                    <span className="mt-1 block text-ink-muted">
                        For inboxes, Sesame needs to receive email for {receivingUpdate.domain} in your AWS account.
                        Updating the stack adds SES receiving and S3 storage. Sending keeps working meanwhile.
                    </span>
                </UpdatePermissionsNotice>
            )}
            {canManage && (
                <Link
                    href={`${base}/settings/aws`}
                    className="block border-t border-divider px-3.5 py-3 text-ui font-semibold text-accent"
                >
                    Change connection
                </Link>
            )}
        </Card>
    );
}

function TeamRow({ member, canManage, activeOwners }: { member: Member; canManage: boolean; activeOwners: number }) {
    const { base } = useWorkspace();
    const path = `${base}/memberships/${member.id}`;
    const invited = member.status === 'invited';
    const editable = canManage && !member.you && (member.role !== 'owner' || invited || activeOwners > 1);

    return (
        <li className="flex items-center gap-3 border-b border-divider px-3.5 py-2.5 last:border-b-0">
            <span className="min-w-0 flex-1">
                <b className="block truncate text-ui">{invited ? member.email : member.name}</b>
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
    const { base, name } = useWorkspace();
    const form = useForm<{ email: string; role: InvitableRole }>({ email: '', role: 'member' });
    const submit = () => form.post(`${base}/memberships`, { onSuccess: onClose, preserveScroll: true });

    return (
        <FormDrawer
            title="Invite teammate"
            description={`They’ll get an email with a link to join ${name}.`}
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Send invite"
            submitting={form.processing}
            note={<span className="text-xs">You can change roles later.</span>}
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
                <span className="text-ui font-semibold">Role</span>
                <RadioCards
                    name="role"
                    options={[...invitableRoles]}
                    value={form.data.role}
                    onChange={(role) => form.setData('role', role)}
                />
                {form.errors.role && <span className="text-xs text-bad">{form.errors.role}</span>}
            </div>
        </FormDrawer>
    );
}

function AccountCard({ account }: { account: Account }) {
    const subscribed = account.marketing_consent_at !== null;

    return (
        <Card title="Your account" actions={<span className="text-xs text-ink-muted">Only you see this</span>} flush>
            <div className="grid md:grid-cols-2">
                <KeyValueList
                    divided
                    items={[
                        { label: 'Name', value: account.name },
                        { label: 'Email', value: account.email },
                    ]}
                    className="border-divider max-md:border-b md:border-r"
                />
                <div className="flex flex-col gap-2.5 px-3.5 pt-3 pb-3.5">
                    <h3 className="m-0 text-xs font-semibold text-ink-muted">Email preferences</h3>
                    <div className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-4 gap-y-1">
                        <b className="text-[13.5px] font-semibold">Product news and tips</b>
                        <div className="row-span-3 mt-px">
                            <Switch
                                checked={subscribed}
                                label="Product news and tips"
                                onChange={(on) =>
                                    router.put(
                                        '/account/email-preferences',
                                        { product_news: on },
                                        { preserveScroll: true },
                                    )
                                }
                            />
                        </div>
                        <p className="m-0 text-ui text-ink-muted">
                            Occasional emails about new features and tips for sending better email. You can turn this
                            off anytime.
                        </p>
                        <span className="text-xs text-ink-muted">
                            {subscribed
                                ? `You agreed on ${longDay(account.marketing_consent_at!)}.`
                                : "You won't get product news. Turn it back on anytime."}
                        </span>
                    </div>
                    <p className="m-0 border-t border-divider pt-2.5 text-xs text-ink-muted">
                        Account emails (sign-in, billing, security) are always sent.
                    </p>
                </div>
            </div>
        </Card>
    );
}
