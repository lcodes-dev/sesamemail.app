import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Question } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import { Counted } from '@/components/Needs';
import Pill from '@/components/Pill';
import ProgressBar from '@/components/ProgressBar';
import ServeTenants, { type Statement } from '@/components/ServeTenants';
import AdminLayout from '@/layouts/AdminLayout';
import { subscriptionPills } from '@/lib/billing';
import { day, number } from '@/lib/format';
import type { TenantTraffic } from '@/types';

interface Props extends Statement {
    tenants: TenantTraffic[];
    serving: boolean;
    billing: boolean;
    account: { id: string; account_id: string | null; regions: string[] } | null;
    production_regions: string[];
    can_operate: boolean;
}

const statusLabels: Record<TenantTraffic['sending_status'], string> = {
    sandbox: 'Sandbox',
    active: 'Active',
    paused: 'Paused',
    suspended: 'Suspended',
};

export default function Index({
    tenants,
    serving,
    billing,
    account,
    production_regions,
    can_operate,
    ...statement
}: Props) {
    const [creating, setCreating] = useState(false);
    const [accepting, setAccepting] = useState(false);
    const canCreate = can_operate && serving && production_regions.length > 0;

    return (
        <AdminLayout title="Tenants">
            <PageHeader
                title="Tenants"
                description="Workspaces that send through your shared AWS account."
                actions={canCreate && <Button onClick={() => setCreating(true)}>New tenant</Button>}
            />

            {serving ? (
                <Card
                    title={<Counted count={tenants.length}>Tenant workspaces</Counted>}
                    actions={
                        account && <span className="font-mono text-xs text-ink-muted">AWS {account.account_id}</span>
                    }
                    flush
                >
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Tenant</th>
                                <th>Status</th>
                                <th className="max-md:hidden">Region</th>
                                <th>Sent today</th>
                                <th className="max-md:hidden">Created</th>
                            </tr>
                        </thead>
                        <tbody>
                            {tenants.map((tenant) => (
                                <tr key={tenant.slug}>
                                    <td>
                                        <Link href={`/admin/tenants/${tenant.slug}`} className="font-semibold">
                                            {tenant.name}
                                        </Link>
                                        <div className="font-mono text-xs text-ink-muted">{tenant.slug}</div>
                                    </td>
                                    <td>
                                        <Pill status={tenant.sending_status}>
                                            {statusLabels[tenant.sending_status]}
                                        </Pill>
                                        {billing && <BillingPill status={tenant.billing_status} />}
                                        {tenant.status_note && (
                                            <div className="mt-1 text-xs text-warn">{tenant.status_note}</div>
                                        )}
                                    </td>
                                    <td className="max-md:hidden">
                                        <code className="font-mono text-[12.5px]">{tenant.home_region}</code>
                                        {tenant.region_status && tenant.region_status !== 'active' && (
                                            <div className="mt-1">
                                                <Pill status={tenant.region_status}>{tenant.region_status}</Pill>
                                            </div>
                                        )}
                                    </td>
                                    <td className="min-w-36">
                                        <div className="mb-1 font-mono text-[12.5px] tabular-nums">
                                            {number(tenant.sent)}
                                            {tenant.daily_quota !== null && (
                                                <span className="text-ink-muted"> of {number(tenant.daily_quota)}</span>
                                            )}
                                        </div>
                                        {tenant.daily_quota !== null && (
                                            <ProgressBar
                                                percent={Math.min(100, (tenant.sent / tenant.daily_quota) * 100)}
                                            />
                                        )}
                                    </td>
                                    <td className="text-ink-muted max-md:hidden">{day(tenant.created_at)}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {tenants.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No tenants yet.</p>}
                </Card>
            ) : (
                <Card>
                    <h2 className="m-0 text-[15px]">No tenants yet</h2>
                    {account ? (
                        <>
                            <p className="mt-1.5 mb-3.5 max-w-xl text-[13.5px] text-ink-muted">
                                Tenants are workspaces that send through this AWS account, each with its own daily quota
                                and region. Turn it on to add the first one.
                            </p>
                            <div className="mb-3.5 flex max-w-xl items-center gap-3 rounded-lg border border-line bg-subtle px-3 py-2.5">
                                <span className="min-w-0">
                                    <b className="block font-semibold">AWS account</b>
                                    <span className="flex flex-wrap items-center gap-1.5 font-mono text-xs text-ink-muted">
                                        {account.account_id}
                                        {account.regions.map((region) => (
                                            <span key={region} className="rounded-full border border-line px-1.5">
                                                {region}
                                            </span>
                                        ))}
                                    </span>
                                </span>
                            </div>
                            {can_operate && (
                                <div className="flex flex-wrap items-center gap-3">
                                    <Button onClick={() => setAccepting(true)}>Serve tenants from this account</Button>
                                    <span className="text-xs text-ink-muted">
                                        Change the account later in Settings.
                                    </span>
                                </div>
                            )}
                        </>
                    ) : (
                        <p className="mt-1.5 mb-0 text-[13.5px] text-ink-muted">
                            Connect an AWS account to a workspace first. Tenants send through it.
                        </p>
                    )}
                </Card>
            )}

            {creating && <CreateTenant regions={production_regions} onClose={() => setCreating(false)} />}
            {accepting && account && (
                <ServeTenants account={account} {...statement} onClose={() => setAccepting(false)} />
            )}
        </AdminLayout>
    );
}

function CreateTenant({ regions, onClose }: { regions: string[]; onClose: () => void }) {
    const form = useForm({ name: '', region: regions[0], owner_email: '' });
    const submit = () => form.post('/admin/tenants', { onSuccess: onClose });

    return (
        <Drawer
            title="New tenant"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Create and invite
                    </Button>
                </>
            }
        >
            <form
                className="flex flex-col gap-3.5"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                <Question
                    title="Who is this tenant?"
                    lead="It starts in the sandbox with the starting quota. Its owner gets an email invitation."
                />
                <Field
                    label="Workspace name"
                    placeholder="Globex"
                    autoFocus
                    value={form.data.name}
                    onChange={(event) => form.setData('name', event.target.value)}
                    error={form.errors.name}
                />
                <Field
                    label="Owner email"
                    type="email"
                    placeholder="owner@globex.com"
                    value={form.data.owner_email}
                    onChange={(event) => form.setData('owner_email', event.target.value)}
                    error={form.errors.owner_email}
                />
                <div>
                    <span className="mb-1.5 block text-[12.5px] font-semibold text-ink-muted">Region</span>
                    <div className="flex flex-wrap gap-1.5">
                        {regions.map((region) => (
                            <button
                                key={region}
                                type="button"
                                aria-pressed={form.data.region === region}
                                onClick={() => form.setData('region', region)}
                                className="min-h-9 cursor-pointer rounded-full border border-line bg-surface px-3 font-mono text-[12.5px] font-semibold text-ink aria-pressed:border-ink aria-pressed:bg-ink aria-pressed:text-page"
                            >
                                {region}
                            </button>
                        ))}
                    </div>
                    {form.errors.region && <span className="text-xs text-bad">{form.errors.region}</span>}
                </div>
            </form>
        </Drawer>
    );
}

function BillingPill({ status }: { status: TenantTraffic['billing_status'] }) {
    const pill = status ? subscriptionPills[status] : { tone: 'bad' as const, label: 'No subscription' };

    return (
        <div className="mt-1">
            <Pill tone={pill.tone}>{pill.label}</Pill>
        </div>
    );
}
