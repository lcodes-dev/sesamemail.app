import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import AutoReply from '@/components/AutoReply';
import Button from '@/components/Button';
import CopyField from '@/components/CopyField';
import InboxKindChoice from '@/components/InboxKindChoice';
import DeliveryChoice, { type Delivery as DeliveryMode } from '@/components/DeliveryChoice';
import Dialog from '@/components/Dialog';
import PageHeader from '@/components/PageHeader';
import ReceivingRecords from '@/components/ReceivingRecords';
import type { DnsRecord } from '@/components/RecordTable';
import AppLayout from '@/layouts/AppLayout';
import { ago } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { Identity, Inbox } from '@/types';

interface Props {
    inbox: Inbox;
    address: string;
    receiving_address: string;
    direct: boolean;
    receiving: {
        id: string;
        name: string;
        status: Identity['status'];
        records: DnsRecord[];
    } | null;
    inbound_mx: DnsRecord | null;
    saved_replies: number;
    can_manage: boolean;
}

const closeEmailText =
    'Your request #{{conversation.number}} is now closed. If you need anything else, just reply to this email and we’ll pick it up again.';

export default function Edit({
    inbox,
    address,
    receiving_address,
    direct,
    receiving,
    inbound_mx,
    saved_replies,
    can_manage,
}: Props) {
    const { base } = useWorkspace();
    const path = `${base}/inboxes/${inbox.id}`;
    const domain = address.split('@')[1];
    const ready = direct ? inbound_mx?.status === 'verified' : receiving?.status === 'verified';
    const records = direct ? (inbound_mx ? [inbound_mx] : []) : (receiving?.records ?? []);

    usePollWhile(!ready, 30000, ['receiving', 'inbound_mx']);
    const [deleting, setDeleting] = useState(false);
    const form = useForm({
        name: inbox.name,
        kind: inbox.kind,
        signature: inbox.signature ?? '',
        auto_reply: inbox.auto_reply,
        auto_reply_text: inbox.auto_reply_text ?? '',
        close_email: inbox.close_email,
        close_email_text: inbox.close_email_text ?? '',
    });
    const field = 'flex flex-col gap-1.5 border-b border-line px-4 py-3.5';
    const input =
        'rounded-lg border border-line bg-surface px-3 text-base outline-none focus:border-primary disabled:bg-fill sm:text-sm';

    return (
        <AppLayout title={`${inbox.name} settings`} parent={{ label: 'Inbox', href: `${base}/inboxes` }}>
            <PageHeader
                title={inbox.name}
                description={
                    <>
                        Emails to <code className="font-mono">{address}</code> arrive here for the whole team
                    </>
                }
            />

            <div className="flex max-w-[640px] flex-col gap-3">
                <div className="flex items-center gap-2 rounded-card border border-line bg-surface px-3.5 py-2.5 text-[13.5px] shadow-card">
                    {!ready ? (
                        <>
                            <span className="size-2 rounded-full bg-warn" />
                            <b>Not receiving</b>
                            <span className="text-ink-muted">
                                ·{' '}
                                {direct
                                    ? `${domain}’s MX record isn’t in place yet`
                                    : `${receiving?.name ?? `in.${domain}`} isn’t verified yet`}
                            </span>
                        </>
                    ) : inbox.last_email_at ? (
                        <>
                            <span className="size-2 rounded-full bg-ok" />
                            <b>Receiving</b>
                            <span className="text-ink-muted">· last email {ago(inbox.last_email_at)}</span>
                        </>
                    ) : (
                        <>
                            <span className="size-2 rounded-full bg-warn" />
                            <b>No email yet</b>
                            <Link href={path} className="ml-auto font-semibold text-ink">
                                Finish setting up
                            </Link>
                        </>
                    )}
                </div>

                <form
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.put(path, { preserveScroll: true });
                    }}
                    className="overflow-hidden rounded-card border border-line bg-surface shadow-card"
                >
                    <label className={field}>
                        <span className="text-[13px] font-semibold">Name</span>
                        <input
                            value={form.data.name}
                            disabled={!can_manage}
                            onChange={(event) => form.setData('name', event.target.value)}
                            className={`${input} h-10`}
                        />
                        {form.errors.name && <span className="text-[13px] text-bad">{form.errors.name}</span>}
                    </label>

                    <div className={field}>
                        <InboxKindChoice
                            value={form.data.kind}
                            onChange={(kind) => can_manage && form.setData('kind', kind)}
                        />
                        {form.errors.kind && <span className="text-[13px] text-bad">{form.errors.kind}</span>}
                    </div>

                    <div className={field}>
                        <span className="text-[13px] font-semibold">Address</span>
                        <code className="font-mono text-[15px]">{address}</code>
                        {!direct && (
                            <span className="flex items-center gap-2 text-xs text-ink-muted">
                                Sesame receives it at
                                <span className="w-72">
                                    <CopyField value={receiving_address} />
                                </span>
                            </span>
                        )}
                    </div>

                    <label className={field}>
                        <span className="text-[13px] font-semibold">Signature</span>
                        <textarea
                            value={form.data.signature}
                            disabled={!can_manage}
                            rows={2}
                            placeholder={`${inbox.name} · ${address.split('@')[1]}`}
                            onChange={(event) => form.setData('signature', event.target.value)}
                            className={`${input} py-2`}
                        />
                        <span className="text-xs text-ink-muted">Added under every reply from this inbox.</span>
                    </label>

                    {form.data.kind === 'support' && (
                        <>
                            <div className="border-b border-line p-3">
                                <AutoReply
                                    enabled={form.data.auto_reply}
                                    text={form.data.auto_reply_text}
                                    onToggle={(enabled) => can_manage && form.setData('auto_reply', enabled)}
                                    onText={(text) => form.setData('auto_reply_text', text)}
                                />
                            </div>

                            <div className="border-b border-line p-3">
                                <AutoReply
                                    title="Email the customer when a conversation is closed"
                                    hint="Tells them it’s done, and that replying opens it again."
                                    enabled={form.data.close_email}
                                    text={form.data.close_email_text}
                                    onToggle={(enabled) => {
                                        if (!can_manage) {
                                            return;
                                        }
                                        form.setData((data) => ({
                                            ...data,
                                            close_email: enabled,
                                            close_email_text: data.close_email_text || closeEmailText,
                                        }));
                                    }}
                                    onText={(text) => form.setData('close_email_text', text)}
                                />
                            </div>
                        </>
                    )}

                    <div className="flex items-center gap-2 border-b border-line px-4 py-3.5">
                        <span className="text-[13px] font-semibold">Saved replies</span>
                        <span className="text-[13px] text-ink-muted">
                            {saved_replies} saved repl{saved_replies === 1 ? 'y' : 'ies'}
                        </span>
                        <Link href={`${base}/saved-replies`} className="ml-auto text-[13px] font-semibold text-ink">
                            Manage
                        </Link>
                    </div>

                    {can_manage && (
                        <footer className="flex justify-end bg-subtle px-4 py-3">
                            <Button type="submit" disabled={form.processing || !form.isDirty}>
                                Save
                            </Button>
                        </footer>
                    )}
                </form>

                {can_manage && (
                    <Delivery
                        path={path}
                        address={address}
                        current={direct ? 'direct' : inbox.forwarded ? 'forward' : 'subdomain'}
                        pending={ready ? [] : records}
                    />
                )}

                {can_manage && (
                    <button
                        type="button"
                        onClick={() => setDeleting(true)}
                        className="mx-1 cursor-pointer self-start border-0 bg-transparent p-0 text-[13px] font-semibold text-bad"
                    >
                        Delete inbox
                    </button>
                )}
            </div>

            {deleting && (
                <Dialog
                    title={`Delete ${inbox.name}?`}
                    lead={`Its conversations are deleted too, and email to ${address} stops arriving in Sesame. Your forward in your current email keeps sending copies until you remove it.`}
                    onClose={() => setDeleting(false)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setDeleting(false)}>
                                Cancel
                            </Button>
                            <Button variant="danger" onClick={() => router.delete(path)}>
                                Delete inbox
                            </Button>
                        </>
                    }
                />
            )}
        </AppLayout>
    );
}

function Delivery({
    path,
    address,
    current,
    pending,
}: {
    path: string;
    address: string;
    current: DeliveryMode;
    pending: DnsRecord[];
}) {
    const { errors } = usePage().props;
    const [mode, setMode] = useState(current);
    const [local, domain] = address.split('@');
    const [saving, setSaving] = useState(false);

    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <div className="flex flex-col gap-2 px-4 py-3.5">
                <DeliveryChoice local={local} domain={domain} value={mode} onChange={setMode} />
                {(mode === 'direct') !== (current === 'direct') && (
                    <p className="m-0 text-xs text-ink-muted">
                        This changes how every inbox on {domain} receives email.
                    </p>
                )}
                {errors.mode && <p className="m-0 text-[13px] text-bad">{errors.mode}</p>}
            </div>
            {mode === current && pending.length > 0 && (
                <div className="flex flex-col gap-2.5 border-t border-line bg-warn-bg px-4 py-3.5">
                    <p className="m-0 text-[13px]">
                        <b className="block">Email can’t reach this inbox yet.</b>
                        {current === 'direct'
                            ? `Add this record where you manage ${domain}, and remove any other MX records there. Until it’s in place, email to @${domain} bounces, and replies come back through in.${domain} instead.`
                            : `Add these records where you manage ${domain}. They only touch in.${domain}, so your normal email keeps working.`}
                    </p>
                    <ReceivingRecords records={pending} />
                    <p className="m-0 text-xs text-ink-muted">
                        We check every 30 seconds while this page is open. New DNS records can take up to 30 minutes to
                        reach every mail server.
                    </p>
                </div>
            )}
            <footer className="flex justify-end bg-subtle px-4 py-3">
                <Button
                    disabled={mode === current || saving}
                    onClick={() =>
                        router.put(
                            `${path}/delivery`,
                            { mode },
                            {
                                onStart: () => setSaving(true),
                                onFinish: () => setSaving(false),
                            },
                        )
                    }
                >
                    Change
                </Button>
            </footer>
        </section>
    );
}
