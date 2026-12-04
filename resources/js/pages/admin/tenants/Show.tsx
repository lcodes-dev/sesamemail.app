import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Question } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import QuotaBar from '@/components/QuotaBar';
import AdminLayout from '@/layouts/AdminLayout';
import { number } from '@/lib/format';

interface Tenant {
    slug: string;
    name: string;
    sending_status: 'sandbox' | 'active' | 'paused' | 'suspended';
    status_note: string | null;
    created_at: string;
}

interface Region {
    region: string;
    status: string;
    provision_error: string | null;
    ses_tenant_name: string | null;
    ses_tenant_aws_status: 'enabled' | 'disabled' | 'reinstated' | null;
    daily_quota: number | null;
    sent_24h: number;
    max_24h: number;
}

interface Member {
    name: string;
    email: string;
    role: string;
    status: string;
}

interface Props {
    tenant: Tenant;
    regions: Region[];
    members: Member[];
    can_operate: boolean;
}

type Task = { kind: 'pause' | 'suspension' } | { kind: 'quota'; region: Region };

export default function Show({ tenant, regions, members, can_operate }: Props) {
    const [task, setTask] = useState<Task | null>(null);
    const base = `/admin/tenants/${tenant.slug}`;
    const stopped = tenant.sending_status === 'paused' || tenant.sending_status === 'suspended';

    return (
        <AdminLayout title={tenant.name} parent={{ label: 'Tenants', href: '/admin/tenants' }}>
            <PageHeader
                title={tenant.name}
                badge={<Pill status={tenant.sending_status}>{tenant.sending_status}</Pill>}
                description={tenant.status_note ?? undefined}
                actions={
                    <>
                        <Button variant="secondary" onClick={() => router.post(`${base}/impersonation`)}>
                            Open as tenant
                        </Button>
                        {tenant.sending_status === 'paused' && (
                            <Button onClick={() => router.delete(`${base}/pause`)}>Resume</Button>
                        )}
                        {tenant.sending_status === 'suspended' && can_operate && (
                            <Button onClick={() => router.delete(`${base}/suspension`)}>Lift suspension</Button>
                        )}
                        {!stopped && (
                            <Button variant="secondary" onClick={() => setTask({ kind: 'pause' })}>
                                Pause
                            </Button>
                        )}
                        {tenant.sending_status !== 'suspended' && can_operate && (
                            <Button variant="danger" onClick={() => setTask({ kind: 'suspension' })}>
                                Suspend
                            </Button>
                        )}
                    </>
                }
            />

            <div className="flex flex-col gap-3">
                <Card title="Regions">
                    <div className="flex flex-col gap-4">
                        {regions.map((region) => (
                            <div key={region.region} className="flex flex-wrap items-end gap-3">
                                <div className="min-w-[240px] flex-1">
                                    <QuotaBar
                                        label={region.region}
                                        used={region.sent_24h}
                                        max={region.daily_quota}
                                        note={
                                            <>
                                                <code className="font-mono">
                                                    {region.ses_tenant_name ?? 'No SES tenant yet'}
                                                </code>
                                                {region.ses_tenant_aws_status === 'disabled' && ' · paused by AWS'}
                                                {region.provision_error && ` · ${region.provision_error}`}
                                            </>
                                        }
                                    />
                                </div>
                                {can_operate && (
                                    <Button variant="secondary" onClick={() => setTask({ kind: 'quota', region })}>
                                        Change quota
                                    </Button>
                                )}
                            </div>
                        ))}
                    </div>
                </Card>

                <Card title="Members" flush>
                    <table className="data-table">
                        <tbody>
                            {members.map((member) => (
                                <tr key={member.email}>
                                    <td>
                                        <b className="font-semibold">{member.name}</b>
                                        <div className="text-xs text-ink-muted">{member.email}</div>
                                    </td>
                                    <td className="text-ink-muted">{member.role}</td>
                                    <td className="text-right">
                                        <Pill status={member.status}>{member.status}</Pill>
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </Card>
            </div>

            {task?.kind === 'quota' && <ChangeQuota base={base} region={task.region} onClose={() => setTask(null)} />}
            {(task?.kind === 'pause' || task?.kind === 'suspension') && (
                <Stop base={base} kind={task.kind} onClose={() => setTask(null)} />
            )}
        </AdminLayout>
    );
}

function Stop({ base, kind, onClose }: { base: string; kind: 'pause' | 'suspension'; onClose: () => void }) {
    const form = useForm({ note: '' });
    const submit = () => form.post(`${base}/${kind}`, { onSuccess: onClose });
    const pause = kind === 'pause';

    return (
        <Drawer
            title={pause ? 'Pause sending' : 'Suspend tenant'}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant={pause ? 'primary' : 'danger'} onClick={submit} disabled={form.processing}>
                        {pause ? 'Pause' : 'Suspend'}
                    </Button>
                </>
            }
        >
            <Question
                title="Why?"
                lead={
                    pause
                        ? 'Mail they send is accepted and held, and their SES tenant stops sending.'
                        : 'Their API sends are refused and their pages turn read-only.'
                }
            />
            <Field
                label="Note the tenant sees"
                autoFocus
                value={form.data.note}
                onChange={(event) => form.setData('note', event.target.value)}
                error={form.errors.note}
            />
        </Drawer>
    );
}

function ChangeQuota({ base, region, onClose }: { base: string; region: Region; onClose: () => void }) {
    const form = useForm({ region: region.region, quota: String(region.daily_quota ?? '') });
    const submit = () => {
        form.transform((data) => ({ ...data, quota: Number(data.quota) }));
        form.post(`${base}/quotas`, { onSuccess: onClose });
    };

    return (
        <Drawer
            title={`Quota in ${region.region}`}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Save quota
                    </Button>
                </>
            }
        >
            <Question
                title="How much may they send a day?"
                lead={`The AWS account sends up to ${number(region.max_24h)} a day here, shared by every tenant.`}
            />
            <Field
                label="Daily quota"
                type="number"
                min={1}
                autoFocus
                value={form.data.quota}
                onChange={(event) => form.setData('quota', event.target.value)}
                error={form.errors.quota}
            />
        </Drawer>
    );
}
