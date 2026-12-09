import { Form, router } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import Dialog from '@/components/Dialog';
import IdentityStatus from '@/components/IdentityStatus';
import PageHeader from '@/components/PageHeader';
import RecordTable, { type DnsRecord } from '@/components/RecordTable';
import AppLayout from '@/layouts/AppLayout';
import { dateTime } from '@/lib/format';
import { usePollWhile, useQuery, useWorkspace } from '@/lib/hooks';
import type { Identity } from '@/types';

interface Props {
    identity: Identity;
    records: (DnsRecord & { purpose: 'dkim' | 'mail_from_mx' | 'mail_from_spf' | 'dmarc' })[];
    senders: { id: string; local_part: string; reply_to: string | null }[];
    campaigns: { id: string; name: string; scheduled_at: string | null }[];
    configuration_set: string | null;
    can_manage: boolean;
}

const purposes = { dkim: 'DKIM', mail_from_mx: 'MAIL FROM', mail_from_spf: 'SPF', dmarc: 'DMARC' };

export default function Show({ identity, records, senders, campaigns, configuration_set, can_manage }: Props) {
    const { base } = useWorkspace();
    const waiting = identity.status === 'pending' || identity.status === 'verifying';
    const isDomain = identity.kind === 'domain';
    const requested = useQuery().has('delete');
    const [deleting, setDeleting] = useState(can_manage && requested);

    usePollWhile(waiting, 5000, ['identity', 'records']);

    const domain = `${base}/identities/${identity.id}`;

    const check = () => router.post(`${domain}/dns-checks`, {}, { preserveScroll: true });
    const resend = () => router.post(`${domain}/resends`, {}, { preserveScroll: true });
    const sendTest = () => router.post(`${domain}/test-sends`, {}, { preserveScroll: true });

    return (
        <AppLayout title={identity.name} parent={{ label: 'Senders', href: `${base}/identities` }}>
            <PageHeader
                title={identity.name}
                badge={<IdentityStatus status={identity.status} />}
                description={
                    <>
                        {isDomain ? 'Domain identity' : 'Email address'} in{' '}
                        <span className="font-mono">{identity.region}</span>
                        {identity.verified_at && ` · verified ${dateTime(identity.verified_at)}`}
                    </>
                }
                actions={
                    can_manage &&
                    (identity.status === 'verified' ? (
                        <Button onClick={sendTest}>Send a test</Button>
                    ) : (
                        <>
                            {!isDomain && !identity.imported && (
                                <Button variant="secondary" onClick={resend}>
                                    Resend email
                                </Button>
                            )}
                            <Button onClick={check}>
                                {identity.status === 'failed'
                                    ? 'Check again'
                                    : isDomain
                                      ? 'Check DNS now'
                                      : 'Check status'}
                            </Button>
                        </>
                    ))
                }
            />

            {identity.imported && (
                <div className="mb-4 rounded-lg bg-fill px-3.5 py-3 text-[13px] text-ink-muted">
                    Imported from your AWS account. Sesame sends from it and follows its status, but never changes or
                    deletes it in AWS.
                </div>
            )}
            {identity.status === 'failed' && identity.last_error && (
                <div className="mb-4 rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">{identity.last_error}</div>
            )}
            {waiting && (
                <div className="mb-4 flex flex-wrap gap-x-2 rounded-lg bg-warn-bg px-3.5 py-3 text-[13px] text-warn">
                    {identity.imported ? (
                        <span>
                            SES hasn’t verified it yet. Finish its setup in the AWS console; Sesame keeps checking.
                        </span>
                    ) : isDomain && records.length === 0 ? (
                        <span>Setting up the identity in SES…</span>
                    ) : isDomain ? (
                        <>
                            <span className="font-semibold">DNS not detected yet.</span>
                            <span>
                                Add these {records.length} records at your DNS provider. Sesame keeps checking
                                {identity.next_check_at && ` (next check ${dateTime(identity.next_check_at)})`};
                                propagation usually takes a few minutes.
                            </span>
                        </>
                    ) : (
                        <span>
                            SES sent a verification link to <span className="font-semibold">{identity.name}</span>. Open
                            it to finish.
                        </span>
                    )}
                </div>
            )}

            {!isDomain && identity.status === 'verified' && (
                <div className="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-warn-bg px-3.5 py-3 text-[13px] text-warn">
                    <span className="flex-1">
                        Mail is signed by Amazon, not by {domainOf(identity.name)}, so strict inboxes may filter it.
                        Verify {domainOf(identity.name)} to sign it yourself and send from any address there.
                    </span>
                    {can_manage && (
                        <ButtonLink href={`${base}/identities?add=${domainOf(identity.name)}`} variant="secondary">
                            Verify {domainOf(identity.name)}
                        </ButtonLink>
                    )}
                </div>
            )}

            <div className="flex flex-col gap-3">
                {isDomain && !identity.imported && (
                    <Card
                        title="DNS records"
                        actions={
                            <span className="text-xs text-ink-muted">Easy DKIM · RSA 2048 · custom MAIL FROM</span>
                        }
                    >
                        <RecordTable
                            records={records.map((record) => ({ ...record, purpose: purposes[record.purpose] }))}
                        />
                    </Card>
                )}

                <div className="grid grid-cols-[repeat(auto-fit,minmax(320px,1fr))] gap-3">
                    {isDomain && (
                        <Senders domain={domain} name={identity.name} senders={senders} canManage={can_manage} />
                    )}
                    <Card title="Configuration">
                        <dl className="m-0 flex flex-col gap-2 text-[13px]">
                            {[
                                ['Region', identity.region],
                                ['Configuration set', configuration_set ?? '—'],
                                ...(isDomain
                                    ? [
                                          ['DKIM', identity.dkim_status ?? '—'],
                                          ['MAIL FROM', identity.mail_from_domain ?? '—'],
                                          ['MAIL FROM status', identity.mail_from_status ?? '—'],
                                      ]
                                    : []),
                            ].map(([label, value]) => (
                                <div key={label} className="flex justify-between gap-4">
                                    <dt className="text-ink-muted">{label}</dt>
                                    <dd className="m-0 font-mono text-xs">{value}</dd>
                                </div>
                            ))}
                        </dl>
                        {can_manage && (
                            <div className="mt-4 border-t border-divider pt-3">
                                <Button variant="danger" onClick={() => setDeleting(true)}>
                                    Delete {isDomain ? 'domain' : 'address'}
                                </Button>
                            </div>
                        )}
                    </Card>
                </div>
            </div>

            {deleting && (
                <DeleteIdentity
                    identity={identity}
                    senders={senders.map((sender) => `${sender.local_part}@`)}
                    campaigns={campaigns}
                    records={records.length}
                    onDelete={() => router.delete(domain)}
                    onClose={() => setDeleting(false)}
                />
            )}
        </AppLayout>
    );
}

function Senders({
    domain,
    name,
    senders,
    canManage,
}: {
    domain: string;
    name: string;
    senders: Props['senders'];
    canManage: boolean;
}) {
    return (
        <Card
            title="Sender addresses"
            description="Any address on a verified domain can send. Listing them lets you pick defaults and per-sender reply-to."
        >
            <div className="flex flex-col">
                {senders.map((sender) => (
                    <div
                        key={sender.id}
                        className="flex items-center justify-between border-b border-divider py-2 text-[13px] last:border-b-0"
                    >
                        <span className="font-mono">
                            {sender.local_part}@{name}
                        </span>
                        {canManage && (
                            <button
                                type="button"
                                className="cursor-pointer border-0 bg-transparent text-xs text-ink-muted hover:text-bad"
                                onClick={() =>
                                    router.delete(`${domain}/senders/${sender.id}`, { preserveScroll: true })
                                }
                            >
                                Remove
                            </button>
                        )}
                    </div>
                ))}
            </div>
            {canManage && (
                <Form
                    action={`${domain}/senders`}
                    method="post"
                    resetOnSuccess
                    options={{ preserveScroll: true }}
                    className="mt-3 flex flex-wrap items-start gap-2"
                >
                    {({ errors, processing }) => (
                        <>
                            <div className="flex min-w-[200px] flex-1 flex-col gap-1">
                                <div className="flex h-9 items-center rounded-lg border border-line bg-surface pr-2.5 font-mono text-[13px]">
                                    <input
                                        name="local_part"
                                        className="h-full min-w-0 flex-1 border-0 bg-transparent px-2.5 font-mono outline-none"
                                        placeholder="support"
                                    />
                                    <span className="text-ink-muted">@{name}</span>
                                </div>
                                {errors.local_part && <span className="text-xs text-bad">{errors.local_part}</span>}
                            </div>
                            <Button type="submit" variant="secondary" disabled={processing}>
                                Add sender
                            </Button>
                        </>
                    )}
                </Form>
            )}
        </Card>
    );
}

function domainOf(email: string) {
    return email.split('@')[1];
}

function DeleteIdentity({
    identity,
    senders,
    campaigns,
    records,
    onDelete,
    onClose,
}: {
    identity: Identity;
    senders: string[];
    campaigns: Props['campaigns'];
    records: number;
    onDelete: () => void;
    onClose: () => void;
}) {
    const [typed, setTyped] = useState('');
    const isDomain = identity.kind === 'domain';
    const what = isDomain ? 'domain' : 'address';
    const effects = [
        {
            title: !isDomain
                ? `${identity.name} stops sending at once`
                : senders.length > 0
                  ? `${senders.length} address${senders.length === 1 ? '' : 'es'} stop sending at once`
                  : `Every address @${identity.name} stops sending at once`,
            detail: `${isDomain && senders.length > 0 ? `${senders.join(', ')}${identity.name}. ` : ''}API calls from ${isDomain ? 'them' : 'it'} start failing.`,
        },
        campaigns.length > 0 && {
            title: `${campaigns.length} campaign${campaigns.length === 1 ? '' : 's'} using ${isDomain ? 'them' : 'it'} pause${campaigns.length === 1 ? 's' : ''}`,
            detail: `${campaigns.map((campaign) => `“${campaign.name}”${campaign.scheduled_at ? `, scheduled for ${dateTime(campaign.scheduled_at)}` : ''}`).join('; ')} wait${campaigns.length === 1 ? 's' : ''} until you pick another sender.`,
        },
        isDomain &&
            records > 0 && {
                title: 'Its DNS records can be removed afterwards',
                detail: `The ${records} records at your DNS provider. Sesame no longer checks them.`,
            },
    ].filter((effect) => effect !== false);

    return (
        <Dialog
            title={`Delete ${identity.name}?`}
            lead={
                <>
                    {identity.imported ? (
                        <>
                            Sesame stops sending from this {what}. It stays in SES in{' '}
                            <code className="font-mono">{identity.region}</code>, untouched.
                        </>
                    ) : (
                        <>
                            Sesame stops sending from this {what} and removes its identity from{' '}
                            <code className="font-mono">{identity.region}</code>. This can’t be undone.
                        </>
                    )}
                </>
            }
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="danger" onClick={onDelete} disabled={typed.trim().toLowerCase() !== identity.name}>
                        Delete {what}
                    </Button>
                </>
            }
        >
            <ul className="m-0 flex list-none flex-col rounded-[10px] border border-line p-0">
                {effects.map((effect) => (
                    <li key={effect.title} className="border-b border-divider px-3 py-2.5 last:border-b-0">
                        <b className="block text-[13px]">{effect.title}</b>
                        <span className="text-xs text-ink-muted">{effect.detail}</span>
                    </li>
                ))}
            </ul>
            <label className="flex flex-col gap-1.5 text-[13px] font-semibold">
                <span>
                    Type <code className="rounded bg-fill px-1 font-mono">{identity.name}</code> to confirm
                </span>
                <input
                    autoFocus
                    autoCapitalize="none"
                    spellCheck={false}
                    value={typed}
                    onChange={(event) => setTyped(event.target.value)}
                    className="h-10 rounded-lg border border-line bg-surface px-2.5 font-mono text-[13px] font-normal outline-none focus:border-primary"
                />
            </label>
        </Dialog>
    );
}
