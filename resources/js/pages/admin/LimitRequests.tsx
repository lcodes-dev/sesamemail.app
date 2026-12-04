import { useForm } from '@inertiajs/react';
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

interface Request {
    id: string;
    reference: string;
    workspace: string;
    region: string;
    kind: 'leave_sandbox' | 'increase';
    current_quota: number;
    requested_quota: number;
    use_case: string;
    status: 'pending' | 'approved' | 'denied';
    decision_note: string | null;
    created_at: string;
    decided_at: string | null;
}

interface Props {
    pending: Request[];
    decided: Request[];
    max_without_review: number;
}

export default function LimitRequests({ pending, decided, max_without_review }: Props) {
    const [deciding, setDeciding] = useState<Request | null>(null);

    return (
        <AdminLayout title="Limit requests">
            <PageHeader
                title="Limit requests"
                description={`Tenants asking to leave the sandbox, or for more than ${number(max_without_review)} a day.`}
            />

            <div className="flex flex-col gap-3">
                <Card title="Waiting for you" flush>
                    <RequestTable requests={pending} onDecide={setDeciding} />
                    {pending.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing waiting.</p>}
                </Card>
                {decided.length > 0 && (
                    <Card title="Recently decided" flush>
                        <RequestTable requests={decided} />
                    </Card>
                )}
            </div>

            {deciding && <Decide request={deciding} onClose={() => setDeciding(null)} />}
        </AdminLayout>
    );
}

function RequestTable({ requests, onDecide }: { requests: Request[]; onDecide?: (request: Request) => void }) {
    return (
        <table className="data-table">
            <tbody>
                {requests.map((request) => (
                    <tr key={request.id}>
                        <td>
                            <b className="font-semibold">{request.workspace}</b>
                            <div className="font-mono text-xs text-ink-muted">
                                {request.reference} · {request.region}
                            </div>
                        </td>
                        <td className="tabular-nums">
                            {number(request.current_quota)} → <b>{number(request.requested_quota)}</b>
                            <div className="text-xs text-ink-muted">
                                {request.kind === 'leave_sandbox' ? 'Leave the sandbox' : 'Increase'}
                            </div>
                        </td>
                        <td className="text-ink-muted max-md:hidden">
                            {dateTime(request.decided_at ?? request.created_at)}
                        </td>
                        <td className="text-right">
                            {onDecide ? (
                                <Button variant="secondary" onClick={() => onDecide(request)}>
                                    Review
                                </Button>
                            ) : (
                                <Pill status={request.status === 'approved' ? 'active' : 'failed'}>
                                    {request.status}
                                </Pill>
                            )}
                        </td>
                    </tr>
                ))}
            </tbody>
        </table>
    );
}

function Decide({ request, onClose }: { request: Request; onClose: () => void }) {
    const form = useForm({ approve: true, quota: String(request.requested_quota), note: '' });
    const decide = (approve: boolean) => {
        form.transform((data) => ({ ...data, approve, quota: Number(data.quota) }));
        form.post(`/admin/limit-requests/${request.id}/decisions`, { onSuccess: onClose });
    };

    return (
        <Drawer
            title={request.reference}
            onClose={onClose}
            footer={
                <>
                    <Button variant="danger" onClick={() => decide(false)} disabled={form.processing}>
                        Deny
                    </Button>
                    <Button onClick={() => decide(true)} disabled={form.processing}>
                        Approve
                    </Button>
                </>
            }
        >
            <Question
                title={`${request.workspace} asks for ${number(request.requested_quota)} a day`}
                lead={`In ${request.region}, up from ${number(request.current_quota)}.`}
            />
            <p className="m-0 rounded-lg bg-fill px-3 py-2.5 text-[13px] whitespace-pre-wrap">{request.use_case}</p>
            <Field
                label="Daily quota to grant"
                type="number"
                min={1}
                value={form.data.quota}
                onChange={(event) => form.setData('quota', event.target.value)}
                error={form.errors.quota}
            />
            <Field
                label="Note to the tenant"
                placeholder="Required when you deny"
                value={form.data.note}
                onChange={(event) => form.setData('note', event.target.value)}
                error={form.errors.note}
            />
        </Drawer>
    );
}
