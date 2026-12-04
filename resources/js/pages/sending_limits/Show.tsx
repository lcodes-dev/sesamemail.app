import { useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Question } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import QuotaBar from '@/components/QuotaBar';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';

interface Region {
    region: string;
    status: string;
    daily_quota: number | null;
    sent_24h: number;
    max_rate: number;
}

interface Request {
    id: string;
    reference: string;
    region: string;
    kind: 'leave_sandbox' | 'increase';
    current_quota: number;
    requested_quota: number;
    status: 'pending' | 'approved' | 'denied';
    decision_note: string | null;
    created_at: string;
    decided_at: string | null;
}

interface Props {
    sending_status: 'sandbox' | 'active' | 'paused' | 'suspended';
    status_note: string | null;
    regions: Region[];
    requests: Request[];
    max_without_review: number;
    can_request: boolean;
}

const statusLead: Record<Props['sending_status'], string> = {
    sandbox: 'You’re in the sandbox with a starting quota. Ask to leave it once you’re ready to send for real.',
    active: 'You can send up to your daily quota in each region.',
    paused: 'Sending is paused. Mail you send is held until it resumes.',
    suspended: 'This workspace is suspended and can’t send.',
};

const requestLabels: Record<Request['status'], string> = {
    pending: 'Under review',
    approved: 'Approved',
    denied: 'Denied',
};

export default function Show({
    sending_status,
    status_note,
    regions,
    requests,
    max_without_review,
    can_request,
}: Props) {
    const [asking, setAsking] = useState(false);
    const pending = requests.filter((request) => request.status === 'pending');
    const canAsk =
        can_request && regions.some((region) => !pending.some((request) => request.region === region.region));

    return (
        <AppLayout title="Sending limits">
            <PageHeader
                title="Sending limits"
                badge={<Pill status={sending_status}>{sending_status}</Pill>}
                description={status_note ?? statusLead[sending_status]}
                actions={
                    canAsk && (
                        <Button onClick={() => setAsking(true)}>
                            {sending_status === 'sandbox' ? 'Leave the sandbox' : 'Ask for more'}
                        </Button>
                    )
                }
            />

            <div className="flex flex-col gap-3">
                <Card title="Active">
                    <div className="grid gap-4 sm:grid-cols-2">
                        {regions.map((region) => (
                            <QuotaBar
                                key={region.region}
                                label={region.region}
                                used={region.sent_24h}
                                max={region.daily_quota}
                                note={`Sent in the last 24 hours · up to ${number(region.max_rate)} a second`}
                            />
                        ))}
                    </div>
                </Card>

                {pending.length > 0 && (
                    <Card title="Under review">
                        <RequestList requests={pending} />
                    </Card>
                )}

                <Card title="Available">
                    <p className="m-0 text-[13px] text-ink-muted">
                        {sending_status === 'sandbox'
                            ? 'Leaving the sandbox is reviewed by a person. Tell us what you send and to whom.'
                            : `Increases up to ${number(max_without_review)} a day are approved at once. Larger ones are reviewed by a person.`}
                    </p>
                </Card>

                {requests.some((request) => request.status !== 'pending') && (
                    <Card title="Past requests">
                        <RequestList requests={requests.filter((request) => request.status !== 'pending')} />
                    </Card>
                )}
            </div>

            {asking && (
                <AskForMore
                    regions={regions.map((region) => region.region)}
                    sandbox={sending_status === 'sandbox'}
                    onClose={() => setAsking(false)}
                />
            )}
        </AppLayout>
    );
}

function RequestList({ requests }: { requests: Request[] }) {
    return (
        <ul className="m-0 flex list-none flex-col gap-2.5 p-0 text-[13.5px]">
            {requests.map((request) => (
                <li key={request.id} className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <code className="font-mono text-[12.5px]">{request.reference}</code>
                    <span>
                        {request.region}: {number(request.current_quota)} → <b>{number(request.requested_quota)}</b> a
                        day
                    </span>
                    <Pill
                        status={
                            request.status === 'pending'
                                ? 'review'
                                : request.status === 'approved'
                                  ? 'active'
                                  : 'failed'
                        }
                    >
                        {requestLabels[request.status]}
                    </Pill>
                    <span className="text-xs text-ink-muted">{dateTime(request.decided_at ?? request.created_at)}</span>
                    {request.decision_note && (
                        <span className="w-full text-xs text-ink-muted">{request.decision_note}</span>
                    )}
                </li>
            ))}
        </ul>
    );
}

function AskForMore({ regions, sandbox, onClose }: { regions: string[]; sandbox: boolean; onClose: () => void }) {
    const { workspace } = usePage().props;
    const form = useForm({ region: regions[0], requested_quota: '', use_case: '' });
    const submit = () => form.post(`/w/${workspace?.slug}/limit-requests`, { onSuccess: onClose });

    return (
        <Drawer
            title={sandbox ? 'Leave the sandbox' : 'Ask for a higher quota'}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Send request
                    </Button>
                </>
            }
        >
            <Question title="How much do you need to send?" lead="Your daily quota, per region." />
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
            <Field
                label="Emails a day"
                type="number"
                min={1}
                placeholder="5000"
                value={form.data.requested_quota}
                onChange={(event) => form.setData('requested_quota', event.target.value)}
                error={form.errors.requested_quota}
            />
            <label className="flex flex-col gap-1.5">
                <span className="text-[12.5px] font-medium">What you send</span>
                <textarea
                    rows={5}
                    className={`rounded-lg border bg-surface px-3 py-2 text-sm outline-none focus:border-primary ${form.errors.use_case ? 'border-bad' : 'border-line'}`}
                    placeholder="What you send, to whom, how recipients opt in, and how you handle bounces."
                    value={form.data.use_case}
                    onChange={(event) => form.setData('use_case', event.target.value)}
                />
                <span className={`text-xs ${form.errors.use_case ? 'text-bad' : 'text-ink-muted'}`}>
                    {form.errors.use_case ?? `${form.data.use_case.length} / 40 characters minimum`}
                </span>
            </label>
        </Drawer>
    );
}
