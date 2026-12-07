import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Choice } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import Stepper from '@/components/Stepper';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { ApprovedEmail, CampaignStatus, ContactList, SenderOption } from '@/types';

interface Row {
    id: string;
    name: string;
    status: CampaignStatus;
    total: number;
    sent: number;
    failed: number;
    list: string;
    template: string;
    number: number;
    scheduled_at: string | null;
}

interface Props {
    campaigns: Row[];
    lists: ContactList[];
    senders: SenderOption[];
    emails: ApprovedEmail[];
    can_edit: boolean;
}

export default function Index({ campaigns, lists, senders, emails, can_edit }: Props) {
    const { base } = useWorkspace();
    const [creating, setCreating] = useState(useQuery().has('new'));

    return (
        <AppLayout title="Campaigns">
            <PageHeader
                title="Campaigns"
                description="One approved email to the subscribed contacts of a list, sent at a steady pace."
                actions={can_edit && <Button onClick={() => setCreating(true)}>New campaign</Button>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Campaign</th>
                            <th>Status</th>
                            <th className="max-sm:hidden">List</th>
                            <th>Sent</th>
                        </tr>
                    </thead>
                    <tbody>
                        {campaigns.map((campaign) => (
                            <tr key={campaign.id}>
                                <td>
                                    <Link href={`${base}/campaigns/${campaign.id}`} className="font-semibold">
                                        {campaign.name}
                                    </Link>
                                    <span className="block text-[12.5px] text-ink-muted">
                                        {campaign.template} v{campaign.number}
                                    </span>
                                </td>
                                <td>
                                    <Pill status={campaign.status}>{campaign.status}</Pill>
                                    {campaign.status === 'scheduled' && campaign.scheduled_at && (
                                        <span className="block text-[12px] text-ink-muted">
                                            {dateTime(campaign.scheduled_at)}
                                        </span>
                                    )}
                                </td>
                                <td className="max-sm:hidden">{campaign.list}</td>
                                <td className="tabular-nums">
                                    {number(campaign.sent)} / {number(campaign.total)}
                                    {campaign.failed > 0 && (
                                        <span className="block text-[12px] text-bad">
                                            {number(campaign.failed)} failed
                                        </span>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {campaigns.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No campaigns yet.</p>}
            </Card>

            {creating && (
                <NewCampaign lists={lists} senders={senders} emails={emails} onClose={() => setCreating(false)} />
            )}
        </AppLayout>
    );
}

const steps = ['Who should get it?', 'Who is it from?', 'Which email?', 'When?'];
const fieldStep: Record<string, number> = { list_id: 0, from_address: 1, template_version_id: 2, subject_override: 2 };

function NewCampaign({
    lists,
    senders,
    emails,
    onClose,
}: Omit<Props, 'campaigns' | 'can_edit'> & { onClose: () => void }) {
    const { base } = useWorkspace();
    const [step, setStep] = useState(0);
    const [later, setLater] = useState(false);
    const form = useForm({
        name: '',
        list_id: lists[0]?.id ?? '',
        from_address: lists[0]?.from_address ?? '',
        template_version_id: emails[0]?.version_id ?? '',
        subject_override: '',
        scheduled_at: '',
    });
    const addresses = senders.filter((sender) => sender.verified).flatMap((sender) => sender.addresses);
    const last = step === steps.length - 1;

    const submit = () => {
        form.transform((data) => ({
            ...data,
            subject_override: data.subject_override || null,
            scheduled_at: later && data.scheduled_at ? new Date(data.scheduled_at).toISOString() : null,
        }));
        form.post(`${base}/campaigns`, {
            onError: (errors) => setStep(Math.min(...Object.keys(errors).map((key) => fieldStep[key] ?? 3))),
        });
    };

    return (
        <Drawer
            title="New campaign"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={step === 0 ? onClose : () => setStep(step - 1)}>
                        {step === 0 ? 'Cancel' : 'Back'}
                    </Button>
                    <Button onClick={last ? submit : () => setStep(step + 1)} disabled={form.processing}>
                        {last ? 'Save draft' : 'Next'}
                    </Button>
                </>
            }
        >
            <Stepper steps={steps} current={step} />
            <form
                className="flex flex-col gap-3.5"
                onSubmit={(event) => {
                    event.preventDefault();
                    if (last) submit();
                    else setStep(step + 1);
                }}
            >
                {step === 0 && (
                    <>
                        {lists.map((list) => (
                            <Choice
                                key={list.id}
                                selected={form.data.list_id === list.id}
                                onSelect={() => {
                                    form.setData((data) => ({
                                        ...data,
                                        list_id: list.id,
                                        from_address: data.from_address || list.from_address || '',
                                    }));
                                }}
                                title={list.name}
                                detail={list.description ?? 'Subscribed contacts only.'}
                            />
                        ))}
                        {lists.length === 0 && <p className="m-0 text-ink-muted">Create a list first.</p>}
                        {form.errors.list_id && <span className="text-xs text-bad">{form.errors.list_id}</span>}
                    </>
                )}
                {step === 1 && (
                    <>
                        <Field
                            label="From address"
                            placeholder="news@acme.io"
                            list="campaign-senders"
                            mono
                            autoFocus
                            value={form.data.from_address}
                            onChange={(event) => form.setData('from_address', event.target.value)}
                            error={form.errors.from_address}
                            hint="Any address at a verified domain, or a verified address."
                        />
                        <datalist id="campaign-senders">
                            {addresses.map((address) => (
                                <option key={address} value={address} />
                            ))}
                        </datalist>
                    </>
                )}
                {step === 2 && (
                    <>
                        {emails.map((email) => (
                            <Choice
                                key={email.version_id}
                                selected={form.data.template_version_id === email.version_id}
                                onSelect={() => form.setData('template_version_id', email.version_id)}
                                title={`${email.template} v${email.number}`}
                                detail={email.subject}
                            />
                        ))}
                        {emails.length === 0 && (
                            <p className="m-0 text-ink-muted">Approve a marketing template first.</p>
                        )}
                        {form.errors.template_version_id && (
                            <span className="text-xs text-bad">{form.errors.template_version_id}</span>
                        )}
                        <Field
                            label="Subject (optional)"
                            placeholder="Uses the template's subject"
                            value={form.data.subject_override}
                            onChange={(event) => form.setData('subject_override', event.target.value)}
                            error={form.errors.subject_override}
                        />
                    </>
                )}
                {step === 3 && (
                    <>
                        <Field
                            label="Campaign name"
                            placeholder="December news"
                            autoFocus
                            value={form.data.name}
                            onChange={(event) => form.setData('name', event.target.value)}
                            error={form.errors.name}
                        />
                        <Choice
                            selected={!later}
                            onSelect={() => setLater(false)}
                            title="When I launch it"
                            detail="It waits as a draft until someone who can launch campaigns starts it."
                        />
                        <Choice
                            selected={later}
                            onSelect={() => setLater(true)}
                            title="At a set time"
                            detail="Launching it schedules it; it starts on its own at that time."
                        />
                        {later && (
                            <Field
                                label="Start at"
                                type="datetime-local"
                                value={form.data.scheduled_at}
                                onChange={(event) => form.setData('scheduled_at', event.target.value)}
                                error={form.errors.scheduled_at}
                            />
                        )}
                    </>
                )}
            </form>
        </Drawer>
    );
}
