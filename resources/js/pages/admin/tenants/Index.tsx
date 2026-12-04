import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Question } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AdminLayout from '@/layouts/AdminLayout';
import { dateTime, number } from '@/lib/format';

interface Tenant {
    slug: string;
    name: string;
    sending_status: 'sandbox' | 'active' | 'paused' | 'suspended';
    status_note: string | null;
    home_region: string;
    region_status: string | null;
    daily_quota: number | null;
    created_at: string;
}

interface Props {
    tenants: Tenant[];
    serving: boolean;
    regions: string[];
    can_operate: boolean;
}

const statusLabels: Record<Tenant['sending_status'], string> = {
    sandbox: 'Sandbox',
    active: 'Active',
    paused: 'Paused',
    suspended: 'Suspended',
};

export default function Index({ tenants, serving, regions, can_operate }: Props) {
    const [creating, setCreating] = useState(false);
    const canCreate = can_operate && serving && regions.length > 0;

    return (
        <AdminLayout title="Tenants">
            <PageHeader
                title="Tenants"
                description={
                    serving ? (
                        'Workspaces that send through the shared AWS account.'
                    ) : (
                        <>
                            Turn on tenant serving in <Link href="/admin/platform-connection">Shared AWS</Link> first.
                        </>
                    )
                }
                actions={canCreate && <Button onClick={() => setCreating(true)}>New tenant</Button>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Tenant</th>
                            <th>Status</th>
                            <th>Region</th>
                            <th className="text-right!">Daily quota</th>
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
                                    <Pill status={tenant.sending_status}>{statusLabels[tenant.sending_status]}</Pill>
                                    {tenant.status_note && (
                                        <div className="mt-1 text-xs text-ink-muted">{tenant.status_note}</div>
                                    )}
                                </td>
                                <td>
                                    <code className="font-mono text-[12.5px]">{tenant.home_region}</code>
                                    {tenant.region_status && tenant.region_status !== 'active' && (
                                        <div className="mt-1">
                                            <Pill status={tenant.region_status}>{tenant.region_status}</Pill>
                                        </div>
                                    )}
                                </td>
                                <td className="text-right tabular-nums">
                                    {tenant.daily_quota === null ? '—' : number(tenant.daily_quota)}
                                </td>
                                <td className="text-ink-muted max-md:hidden">{dateTime(tenant.created_at)}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {tenants.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No tenants yet.</p>}
            </Card>

            {creating && <CreateTenant regions={regions} onClose={() => setCreating(false)} />}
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
