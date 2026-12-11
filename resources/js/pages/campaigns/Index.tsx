import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import Drawer from '@/components/Drawer';
import Icon from '@/components/Icon';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import ProgressBar from '@/components/ProgressBar';
import AppLayout from '@/layouts/AppLayout';
import { day, dateTime, number } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { ApprovedEmail, CampaignStatus, SenderOption } from '@/types';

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

interface Audience {
    id: string;
    name: string;
    from_address: string | null;
    subscribed: number;
}

interface Props {
    campaigns: Row[];
    lists: Audience[];
    senders: SenderOption[];
    emails: ApprovedEmail[];
    inboxes: { id: string; name: string }[];
    reply_inbox_id: string | null;
    can_manage: boolean;
}

export default function Index({ campaigns, lists, senders, emails, inboxes, reply_inbox_id, can_manage }: Props) {
    const { base } = useWorkspace();
    const [creating, setCreating] = useState(useQuery().has('new'));

    return (
        <AppLayout title="Campaigns">
            <PageHeader
                title="Campaigns"
                description="Paced sends to your lists. Only approved templates can be used."
                actions={can_manage && <Button onClick={() => setCreating(true)}>New campaign</Button>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Campaign</th>
                            <th>Status</th>
                            <th className="w-[22%]">Progress</th>
                            <th className="max-sm:hidden">Audience</th>
                            <th className="max-md:hidden">Template</th>
                        </tr>
                    </thead>
                    <tbody>
                        {campaigns.map((campaign) => {
                            const done = campaign.sent + campaign.failed;

                            return (
                                <tr key={campaign.id}>
                                    <td>
                                        <Link
                                            href={`${base}/campaigns/${campaign.id}`}
                                            className="font-semibold text-ink"
                                        >
                                            {campaign.name}
                                        </Link>
                                    </td>
                                    <td>
                                        <Pill status={campaign.status}>{campaign.status}</Pill>
                                        {campaign.status === 'scheduled' && campaign.scheduled_at && (
                                            <span className="block text-xs text-ink-muted">
                                                {dateTime(campaign.scheduled_at)}
                                            </span>
                                        )}
                                    </td>
                                    <td>
                                        {campaign.total > 0 && (
                                            <ProgressBar
                                                percent={(done / campaign.total) * 100}
                                                striped={campaign.status === 'sending'}
                                            />
                                        )}
                                        <span className="mt-1 block text-xs text-ink-muted tabular-nums">
                                            {number(done)} of {number(campaign.total)}
                                            {campaign.failed > 0 && (
                                                <span className="text-bad"> · {number(campaign.failed)} failed</span>
                                            )}
                                        </span>
                                    </td>
                                    <td className="max-sm:hidden">{campaign.list}</td>
                                    <td className="text-ink-muted max-md:hidden">
                                        {campaign.template} v{campaign.number}
                                    </td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
                {campaigns.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No campaigns yet.</p>}
            </Card>

            {creating && (
                <NewCampaign
                    lists={lists}
                    senders={senders}
                    emails={emails}
                    inboxes={inboxes}
                    reply_inbox_id={reply_inbox_id}
                    remembered={campaigns.length > 0}
                    onClose={() => setCreating(false)}
                />
            )}
        </AppLayout>
    );
}

const times = Array.from({ length: 48 }, (_, slot) =>
    [Math.floor(slot / 2), (slot % 2) * 30].map((part) => String(part).padStart(2, '0')).join(':'),
);
const weekday = new Intl.DateTimeFormat('en', { weekday: 'short', month: 'short', day: 'numeric' });

function tomorrow() {
    const date = new Date(Date.now() + 86_400_000);

    return [date.getFullYear(), date.getMonth() + 1, date.getDate()]
        .map((part) => String(part).padStart(2, '0'))
        .join('-');
}

function NewCampaign({
    lists,
    senders,
    emails,
    inboxes,
    reply_inbox_id,
    remembered,
    onClose,
}: Pick<Props, 'lists' | 'senders' | 'emails' | 'inboxes' | 'reply_inbox_id'> & {
    remembered: boolean;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const addresses = senders
        .filter((sender) => sender.verified)
        .flatMap((sender) => sender.addresses.map((address) => ({ address, sender })));
    const fromFor = (list?: Audience) =>
        addresses.find(({ address }) => address === list?.from_address)?.address ?? addresses[0]?.address ?? '';
    const [later, setLater] = useState(false);
    const [when, setWhen] = useState({ date: tomorrow(), time: '09:00' });
    const form = useForm({
        list_id: lists[0]?.id ?? '',
        from_address: fromFor(lists[0]),
        template_version_id: emails[0]?.version_id ?? '',
        reply_inbox_id: remembered ? reply_inbox_id : (inboxes[0]?.id ?? null),
        skip_unengaged: true,
    });
    const replyInbox = inboxes.find((inbox) => inbox.id === form.data.reply_inbox_id);
    const errors: Partial<Record<string, string>> = form.errors;
    const list = lists.find((list) => list.id === form.data.list_id);
    const email = emails.find((email) => email.version_id === form.data.template_version_id);
    const at = new Date(`${when.date}T${when.time}`);
    const ready = list && email && form.data.from_address !== '';

    const submit = () => {
        form.transform((data) => ({
            ...data,
            name: email?.template ?? '',
            scheduled_at: later ? at.toISOString() : null,
            launch: true,
        }));
        form.post(`${base}/campaigns`);
    };

    return (
        <Drawer
            title="New campaign"
            onClose={onClose}
            footer={
                <div className="flex w-full flex-col gap-3">
                    {ready && (
                        <div className="rounded-[10px] bg-warn-bg px-3.5 py-2.5 text-[13px]">
                            <b>
                                {number(list.subscribed)} subscriber{list.subscribed === 1 ? '' : 's'}
                            </b>{' '}
                            in {list.name} get <b>{email.template}</b> from {form.data.from_address}{' '}
                            {later ? (
                                <b>
                                    at {when.time} on {weekday.format(at)}
                                </b>
                            ) : (
                                <b>right away</b>
                            )}
                            .
                        </div>
                    )}
                    {errors.campaign && <span className="text-xs text-bad">{errors.campaign}</span>}
                    <div className="flex items-center justify-between">
                        <Button variant="secondary" onClick={onClose}>
                            Cancel
                        </Button>
                        <Button onClick={submit} disabled={!ready || form.processing}>
                            {later ? 'Schedule campaign' : 'Send now'}
                        </Button>
                    </div>
                </div>
            }
        >
            <form
                className="flex flex-col gap-4"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                <Section title="Audience" note="Confirmed subscribers only" error={errors.list_id}>
                    {lists.length === 0 ? (
                        <Empty href={`${base}/contact-lists`}>Create a list first.</Empty>
                    ) : (
                        <Select
                            icon="audience"
                            value={form.data.list_id}
                            onChange={(id) =>
                                form.setData((data) => ({
                                    ...data,
                                    list_id: id,
                                    from_address: fromFor(lists.find((list) => list.id === id)),
                                }))
                            }
                            options={lists.map((list) => ({
                                value: list.id,
                                label: `${list.name} · ${number(list.subscribed)} subscribed`,
                            }))}
                        />
                    )}
                    <label className="flex cursor-pointer items-start gap-2.5 text-[13px]">
                        <input
                            type="checkbox"
                            className="mt-0.5"
                            checked={form.data.skip_unengaged}
                            onChange={(event) => form.setData('skip_unengaged', event.target.checked)}
                        />
                        <span>
                            Skip people who stopped engaging
                            <span className="block text-xs text-ink-muted">
                                Leaves out anyone who got 5 or more campaigns in the last 6 months and opened or clicked
                                none. Mailing them hurts how inboxes treat everyone else.
                            </span>
                        </span>
                    </label>
                </Section>

                <Section title="From" error={errors.from_address}>
                    {addresses.length === 0 ? (
                        <Empty href={`${base}/identities`}>Verify a sender first.</Empty>
                    ) : (
                        <Select
                            icon="senders"
                            value={form.data.from_address}
                            onChange={(address) => form.setData('from_address', address)}
                            options={addresses.map(({ address, sender }) => ({
                                value: address,
                                label: sender.kind === 'domain' ? `${address} · Domain ${sender.name}` : address,
                            }))}
                        />
                    )}
                </Section>

                {inboxes.length > 0 && (
                    <Section
                        title="When people reply to this campaign"
                        note="Remembered for next time"
                        error={errors.reply_inbox_id}
                    >
                        <div className="overflow-hidden rounded-[10px] border border-line">
                            <label className="flex cursor-pointer items-center gap-3 border-b border-line bg-surface px-3 py-2.5 has-checked:bg-primary/10">
                                <input
                                    type="radio"
                                    name="replies"
                                    checked={replyInbox !== undefined}
                                    onChange={() => form.setData('reply_inbox_id', inboxes[0].id)}
                                />
                                <b className="flex-1 text-[13.5px]">Collect them in an inbox</b>
                                {inboxes.length > 1 && replyInbox && (
                                    <select
                                        aria-label="Inbox"
                                        value={replyInbox.id}
                                        onChange={(event) => form.setData('reply_inbox_id', event.target.value)}
                                        className="h-8 cursor-pointer rounded-lg border border-line bg-surface px-2 text-[13px] font-semibold"
                                    >
                                        {inboxes.map((inbox) => (
                                            <option key={inbox.id} value={inbox.id}>
                                                {inbox.name}
                                            </option>
                                        ))}
                                    </select>
                                )}
                            </label>
                            <label className="flex cursor-pointer items-center gap-3 bg-surface px-3 py-2.5 has-checked:bg-primary/10">
                                <input
                                    type="radio"
                                    name="replies"
                                    checked={replyInbox === undefined}
                                    onChange={() => form.setData('reply_inbox_id', null)}
                                />
                                <b className="text-[13.5px]">Don’t collect them</b>
                                <span className="text-xs text-ink-muted">
                                    They go straight to {form.data.from_address || 'the From address'}
                                </span>
                            </label>
                        </div>
                        {replyInbox && (
                            <span className="text-xs text-ink-muted">
                                Replies come back to Sesame and appear in the <b>{replyInbox.name}</b> inbox, tagged
                                with this campaign. Sets the Reply-To header.
                            </span>
                        )}
                    </Section>
                )}

                <Section title="Email" note="Approved templates only" error={errors.template_version_id}>
                    {emails.length === 0 ? (
                        <Empty href={`${base}/templates`}>Approve a marketing template first.</Empty>
                    ) : (
                        <div className="flex flex-col gap-2">
                            {emails.map((option) => (
                                <label
                                    key={option.version_id}
                                    className="flex cursor-pointer items-center gap-3 rounded-[10px] border border-line bg-surface px-3 py-2.5 has-checked:border-ink"
                                >
                                    <input
                                        type="radio"
                                        name="email"
                                        className="sr-only"
                                        checked={option.version_id === form.data.template_version_id}
                                        onChange={() => form.setData('template_version_id', option.version_id)}
                                    />
                                    <span className="grid size-8 flex-none place-items-center rounded-lg bg-fill">
                                        <Icon name="templates" className="size-4" />
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <b className="block text-[13.5px]">
                                            {option.template} v{option.number}
                                        </b>
                                        <span className="block truncate text-xs text-ink-muted">
                                            “{option.subject}”
                                            {option.approved_at && ` · approved ${day(option.approved_at)}`}
                                        </span>
                                    </span>
                                    <a
                                        href={`${base}/templates/${option.template_id}`}
                                        target="_blank"
                                        rel="noreferrer"
                                        className="text-[13px] font-semibold text-ink"
                                    >
                                        Preview
                                    </a>
                                </label>
                            ))}
                            {emails.length === 1 && (
                                <span className="text-xs text-ink-muted">
                                    It’s the only approved template, so it’s picked for you.
                                </span>
                            )}
                        </div>
                    )}
                </Section>

                <Section title="When" error={errors.scheduled_at}>
                    <div className="grid grid-cols-2 gap-2">
                        {[false, true].map((option) => (
                            <button
                                key={String(option)}
                                type="button"
                                aria-pressed={later === option}
                                onClick={() => setLater(option)}
                                className="flex h-11 cursor-pointer items-center gap-2.5 rounded-[10px] border border-line bg-surface px-3 text-left text-[13.5px] font-semibold text-ink aria-pressed:border-ink"
                            >
                                <span
                                    className={`size-4 rounded-full border-2 ${later === option ? 'border-[5px] border-ink' : 'border-line'}`}
                                />
                                {option ? 'Scheduled' : 'Now'}
                            </button>
                        ))}
                    </div>
                    {later && (
                        <>
                            <div className="grid grid-cols-[1fr_7rem] gap-2">
                                <input
                                    type="date"
                                    aria-label="Date"
                                    value={when.date}
                                    min={new Date().toISOString().slice(0, 10)}
                                    onChange={(event) => setWhen({ ...when, date: event.target.value })}
                                    className="h-11 rounded-[10px] border border-line bg-surface px-3 text-[13.5px] outline-none focus:border-primary"
                                />
                                <select
                                    aria-label="Time"
                                    value={when.time}
                                    onChange={(event) => setWhen({ ...when, time: event.target.value })}
                                    className="h-11 rounded-[10px] border border-line bg-surface px-3 font-mono text-[13px] outline-none focus:border-primary"
                                >
                                    {times.map((time) => (
                                        <option key={time}>{time}</option>
                                    ))}
                                </select>
                            </div>
                            <span className="text-xs text-ink-muted">
                                Starts at {when.time} your time ({Intl.DateTimeFormat().resolvedOptions().timeZone}).
                            </span>
                        </>
                    )}
                </Section>
            </form>
        </Drawer>
    );
}

function Section({
    title,
    note,
    error,
    children,
}: {
    title: string;
    note?: string;
    error?: string;
    children: React.ReactNode;
}) {
    return (
        <section className="flex flex-col gap-2">
            <header className="flex items-baseline">
                <h3 className="m-0 text-[13.5px] font-bold">{title}</h3>
                {note && <span className="ml-auto text-xs text-ink-muted">{note}</span>}
            </header>
            {children}
            {error && <span className="text-xs text-bad">{error}</span>}
        </section>
    );
}

function Select({
    icon,
    value,
    onChange,
    options,
}: {
    icon: 'audience' | 'senders';
    value: string;
    onChange: (value: string) => void;
    options: { value: string; label: string }[];
}) {
    return (
        <span className="relative flex items-center">
            <Icon name={icon} className="pointer-events-none absolute left-3 size-4 text-ink-muted" />
            <select
                value={value}
                onChange={(event) => onChange(event.target.value)}
                className="h-11 w-full cursor-pointer rounded-[10px] border border-line bg-surface pr-3 pl-9 text-[13.5px] font-semibold text-ink outline-none focus:border-primary"
            >
                {options.map((option) => (
                    <option key={option.value} value={option.value}>
                        {option.label}
                    </option>
                ))}
            </select>
        </span>
    );
}

function Empty({ href, children }: { href: string; children: React.ReactNode }) {
    return (
        <Link href={href} className="rounded-[10px] border border-dashed border-line px-3 py-2.5 text-[13px] text-ink">
            {children}
        </Link>
    );
}
