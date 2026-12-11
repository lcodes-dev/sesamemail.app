import { Form, router } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Dialog from '@/components/Dialog';
import Drawer from '@/components/Drawer';
import IdentityStatus from '@/components/IdentityStatus';
import RecordTable, { type DnsRecord } from '@/components/RecordTable';
import { dateTime, day } from '@/lib/format';
import { usePollWhile, useQuery, useWorkspace } from '@/lib/hooks';
import type { Identity } from '@/types';

export interface Selected {
    identity: Identity;
    records: (DnsRecord & {
        purpose: 'dkim' | 'mail_from_mx' | 'mail_from_spf' | 'dmarc';
    })[];
    senders: { id: string; local_part: string; reply_to: string | null }[];
    campaigns: { id: string; name: string; scheduled_at: string | null }[];
}

interface Props extends Selected {
    inboxes: { local_part: string; inbox: string }[];
    receives: Identity['status'] | null;
    canManage: boolean;
}

const purposes = {
    dkim: 'DKIM',
    mail_from_mx: 'MAIL FROM',
    mail_from_spf: 'SPF',
    dmarc: 'DMARC',
};

export default function IdentityDrawer({ identity, records, senders, campaigns, inboxes, receives, canManage }: Props) {
    const { base } = useWorkspace();
    const requested = useQuery().has('delete');
    const [deleting, setDeleting] = useState(canManage && requested);
    const waiting = identity.status === 'pending' || identity.status === 'verifying';
    const isDomain = identity.kind === 'domain';
    const href = `${base}/identities/${identity.id}`;
    const domain = isDomain ? identity.name : identity.name.split('@')[1];

    usePollWhile(waiting, 5000, ['selected', 'identities', 'addresses']);

    const post = (path: string) => router.post(`${href}/${path}`, {}, { preserveScroll: true });
    const close = () => router.visit(`${base}/identities`, { preserveScroll: true });

    return (
        <Drawer
            title={identity.name}
            badge={<IdentityStatus status={identity.status} />}
            onClose={close}
            footer={
                canManage && (
                    <>
                        <Button variant="danger" onClick={() => setDeleting(true)}>
                            Delete {isDomain ? 'domain' : 'address'}
                        </Button>
                        {!isDomain && !identity.imported && identity.status !== 'verified' && (
                            <Button variant="secondary" onClick={() => post('resends')}>
                                Resend email
                            </Button>
                        )}
                        {!isDomain && identity.status === 'verified' && (
                            <ButtonLink href={`${base}/identities?add=${domain}`} variant="secondary">
                                Add {domain} as a domain
                            </ButtonLink>
                        )}
                        {identity.status === 'verified' ? (
                            <Button onClick={() => post('test-sends')}>Send a test</Button>
                        ) : (
                            <Button onClick={() => post('dns-checks')}>
                                {identity.status === 'failed'
                                    ? 'Check again'
                                    : isDomain
                                      ? 'Add records and verify'
                                      : 'I clicked the link'}
                            </Button>
                        )}
                    </>
                )
            }
        >
            <p className="m-0 text-ink-muted">{lead(identity, records.length, inboxes)}</p>

            {identity.status === 'failed' && identity.last_error && (
                <div className="rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">{identity.last_error}</div>
            )}

            <dl className="m-0 flex flex-col text-[13px]">
                {[
                    ['Sends', sends(identity)],
                    ['Receives', receiving(isDomain, inboxes, receives)],
                    ['Region', <code className="font-mono">{identity.region}</code>],
                    ...(isDomain ? [] : [['Added', day(identity.created_at)]]),
                ].map(([label, value]) => (
                    <div key={label as string} className="flex gap-4 border-b border-divider px-3 py-2 last:border-b-0">
                        <dt className="w-28 flex-none text-ink-muted">{label}</dt>
                        <dd className="m-0">{value}</dd>
                    </div>
                ))}
            </dl>

            {isDomain && <Senders href={href} domain={identity.name} senders={senders} canManage={canManage} />}

            {isDomain && !identity.imported && records.length > 0 && (
                <section className="flex flex-col gap-2">
                    <h3 className="m-0 text-[13px] font-semibold text-ink-muted">DNS records</h3>
                    <RecordTable
                        records={records.map((record) => ({
                            ...record,
                            purpose: purposes[record.purpose],
                        }))}
                    />
                    {waiting && identity.next_check_at && (
                        <span className="text-xs text-ink-muted">
                            Sesame keeps checking, next at {dateTime(identity.next_check_at)}.
                        </span>
                    )}
                </section>
            )}

            {isDomain && identity.status === 'verified' && (
                <section className="flex flex-col gap-1.5 text-[13px]">
                    <h3 className="m-0 text-[13px] font-semibold text-ink-muted">Watch your reputation</h3>
                    <p className="m-0 text-ink-muted">
                        Gmail doesn’t tell SES who marked your email as spam, so Sesame can’t see your Gmail spam rate.
                        Add {identity.name} to{' '}
                        <a href="https://postmaster.google.com" target="_blank" rel="noreferrer" className="underline">
                            Google Postmaster Tools
                        </a>{' '}
                        and keep it under 0.1% (Gmail and Yahoo start rejecting mail at 0.3%).
                    </p>
                </section>
            )}

            {!isDomain && !identity.imported && (
                <div className="rounded-lg bg-warn-bg px-3.5 py-3 text-[13px] text-warn">
                    Mail from this address isn’t signed by {domain}, so strict inboxes may filter it. Add {domain} as a
                    domain to sign it yourself, send from any address there and receive too.
                </div>
            )}

            {deleting && (
                <DeleteIdentity
                    identity={identity}
                    senders={senders.map((sender) => `${sender.local_part}@`)}
                    campaigns={campaigns}
                    records={records.length}
                    onDelete={() => router.delete(href)}
                    onClose={() => setDeleting(false)}
                />
            )}
        </Drawer>
    );
}

function lead(identity: Identity, records: number, inboxes: Props['inboxes']) {
    if (identity.imported) {
        return identity.status === 'verified'
            ? 'Imported from your AWS account. Sesame sends from it and follows its status, but never changes or deletes it in AWS.'
            : 'Imported from your AWS account. SES hasn’t verified it yet: finish its setup in the AWS console and Sesame keeps checking.';
    }
    if (identity.kind === 'email') {
        return identity.status === 'verified'
            ? 'Only this exact address can send. Single addresses can’t receive.'
            : 'We emailed a confirmation link to this address. Once someone clicks it, it can send. The link expires 24 hours after it was sent.';
    }
    if (identity.status !== 'verified') {
        return records === 0
            ? 'Setting up the domain in SES…'
            : `${identity.name} can’t send yet. Add these ${records} records where you manage the domain, then check again. Receiving can be set up once it sends.`;
    }
    const receiving = inboxes.map((inbox) => `${inbox.local_part}@`);

    return `Any address at ${identity.name} can send.${
        receiving.length > 0
            ? ` ${receiving.join(' and ')} also receive${receiving.length === 1 ? 's' : ''}, into ${receiving.length === 1 ? 'its inbox' : 'their inboxes'}.`
            : ''
    }`;
}

function sends(identity: Identity) {
    if (identity.status === 'verified') {
        return 'Ready';
    }
    if (identity.status === 'failed') {
        return 'Failed';
    }

    return identity.kind === 'domain' ? 'Waiting for DNS' : 'Waiting for click';
}

function receiving(isDomain: boolean, inboxes: Props['inboxes'], receives: Props['receives']) {
    if (inboxes.length > 0) {
        return inboxes.map((inbox) => `${inbox.local_part}@ → ${inbox.inbox} inbox`).join(' · ');
    }
    if (!isDomain) {
        return 'Send only';
    }
    if (receives === 'verified') {
        return 'Ready, no inbox yet';
    }

    return receives ? 'Waiting for DNS' : 'Not set up';
}

function Senders({
    href,
    domain,
    senders,
    canManage,
}: {
    href: string;
    domain: string;
    senders: Selected['senders'];
    canManage: boolean;
}) {
    return (
        <section className="flex flex-col gap-2">
            <h3 className="m-0 text-[13px] font-semibold text-ink-muted">Addresses in use</h3>
            {senders.length > 0 && (
                <div className="flex flex-wrap gap-2">
                    {senders.map((sender) => (
                        <span
                            key={sender.id}
                            className="inline-flex h-8 items-center gap-1.5 rounded-full border border-line bg-surface pr-1.5 pl-3 text-[13px] font-semibold"
                        >
                            {sender.local_part}@{domain}
                            {canManage && (
                                <button
                                    type="button"
                                    aria-label={`Remove ${sender.local_part}@${domain}`}
                                    className="grid size-5 cursor-pointer place-items-center rounded-full border-0 bg-transparent text-ink-muted hover:bg-fill hover:text-bad"
                                    onClick={() =>
                                        router.delete(`${href}/senders/${sender.id}`, {
                                            preserveScroll: true,
                                        })
                                    }
                                >
                                    ×
                                </button>
                            )}
                        </span>
                    ))}
                </div>
            )}
            {canManage && (
                <Form
                    action={`${href}/senders`}
                    method="post"
                    resetOnSuccess
                    options={{ preserveScroll: true }}
                    className="flex flex-wrap items-start gap-2"
                >
                    {({ errors, processing }) => (
                        <>
                            <div className="flex min-w-[200px] flex-1 flex-col gap-1">
                                <div className="flex h-9 items-center rounded-lg border border-line bg-surface pr-2.5 font-mono text-[13px]">
                                    <input
                                        name="local_part"
                                        aria-label="New address"
                                        className="h-full min-w-0 flex-1 border-0 bg-transparent px-2.5 font-mono outline-none"
                                        placeholder="support"
                                    />
                                    <span className="text-ink-muted">@{domain}</span>
                                </div>
                                {errors.local_part && <span className="text-xs text-bad">{errors.local_part}</span>}
                            </div>
                            <Button type="submit" variant="secondary" disabled={processing}>
                                Add
                            </Button>
                        </>
                    )}
                </Form>
            )}
        </section>
    );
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
    campaigns: Selected['campaigns'];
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
                identity.imported ? (
                    <>
                        Sesame stops sending from this {what}. It stays in SES in{' '}
                        <code className="font-mono">{identity.region}</code>, untouched.
                    </>
                ) : (
                    <>
                        Sesame stops sending from this {what} and removes its identity from{' '}
                        <code className="font-mono">{identity.region}</code>. This can’t be undone.
                    </>
                )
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
