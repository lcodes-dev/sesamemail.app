import { Form, router } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';
import Drawer from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import IdentityStatus from '@/components/identities/IdentityStatus';
import KeyValueList from '@/components/ui/KeyValueList';
import Notice, { UpdatePermissionsNotice } from '@/components/ui/Notice';
import RecordTable from '@/components/ui/RecordTable';
import { dateTime, day } from '@/lib/format';
import { usePollWhile, useQuery, useWorkspace } from '@/lib/hooks';
import type { DnsRecord, Identity } from '@/types';

export interface Selected {
    identity: Identity;
    records: (DnsRecord & {
        purpose: 'dkim' | 'mail_from_mx' | 'mail_from_spf' | 'dmarc';
    })[];
    senders: { id: string; local_part: string; reply_to: string | null }[];
    campaigns: { id: string; name: string; scheduled_at: string | null }[];
    permissions_outdated: boolean;
    update_permissions_url: string | null;
}

interface Props extends Selected {
    inboxes: { local_part: string; inbox: string }[];
    receives: Identity['status'] | null;
}

const purposes = {
    dkim: 'DKIM',
    mail_from_mx: 'MAIL FROM',
    mail_from_spf: 'SPF',
    dmarc: 'DMARC',
};

export default function IdentityDrawer({
    identity,
    records,
    senders,
    campaigns,
    inboxes,
    receives,
    permissions_outdated,
    update_permissions_url,
}: Props) {
    const { base } = useWorkspace();
    const requested = useQuery().has('delete');
    const [deleting, setDeleting] = useState(requested);
    const waiting = identity.status === 'pending' || identity.status === 'verifying';
    const isDomain = identity.kind === 'domain';
    const href = `${base}/identities/${identity.id}`;
    const domain = isDomain ? identity.name : identity.name.split('@')[1];
    const found = isDomain && waiting && identity.dns_found_at !== null;
    const needsDns = isDomain && !identity.imported && identity.status !== 'verified' && records.length > 0 && !found;
    const provider = needsDns ? identity.dns_provider : null;
    const verifiedRecords = records.filter((record) => record.status === 'verified').length;

    usePollWhile(waiting, 5000, ['selected', 'identities', 'addresses']);

    const post = (path: string) => router.post(`${href}/${path}`, {}, { preserveScroll: true });
    const close = () => router.visit(`${base}/identities`, { preserveScroll: true });

    return (
        <Drawer
            title={identity.name}
            badge={<IdentityStatus status={identity.status} found={found} />}
            onClose={close}
            footer={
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
                        <Button variant={provider ? 'secondary' : 'primary'} onClick={() => post('dns-checks')}>
                            {checkLabel(identity.status, isDomain, Boolean(provider || found))}
                        </Button>
                    )}
                </>
            }
        >
            <p className="m-0 text-ink-muted">{lead(identity, records.length, inboxes, provider, found)}</p>

            {found && (
                <Notice tone="info" icon="clock">
                    We detected the required DNS records for {identity.name}. We’re waiting on AWS to confirm them
                    before the domain is accepted — this usually takes a few minutes, occasionally longer, and Sesame
                    keeps checking.
                </Notice>
            )}

            {provider && <ConnectProvider href={href} identity={identity} provider={provider} records={records} />}

            {needsDns &&
                !provider &&
                permissions_outdated &&
                (update_permissions_url ? (
                    <UpdatePermissionsNotice url={update_permissions_url}>
                        If your DNS is at Cloudflare or GoDaddy, Sesame can add these records for you once you update
                        its AWS permissions.
                    </UpdatePermissionsNotice>
                ) : (
                    <Notice tone="info">
                        If your DNS is at Cloudflare or GoDaddy, Sesame can add these records for you once an owner
                        updates its AWS permissions.
                    </Notice>
                ))}

            {identity.status === 'failed' && identity.last_error && <Notice tone="bad">{identity.last_error}</Notice>}

            <KeyValueList
                divided
                labelWidth="112px"
                items={[
                    { label: 'Sends', value: sends(identity) },
                    { label: 'Receives', value: receiving(isDomain, inboxes, receives) },
                    { label: 'Region', value: <code className="font-mono">{identity.region}</code> },
                    ...(isDomain ? [] : [{ label: 'Added', value: day(identity.created_at) }]),
                ]}
            />

            {isDomain && <Senders href={href} domain={identity.name} senders={senders} />}

            {isDomain && !identity.imported && records.length > 0 && (
                <section className="flex flex-col gap-2">
                    <div className="flex items-baseline justify-between gap-2">
                        <h3 className="m-0 text-ui font-semibold text-ink-muted">
                            {provider ? `Prefer to do it yourself? Add these at ${provider}.` : 'DNS records'}
                        </h3>
                        {identity.status !== 'verified' && (
                            <span className="text-xs text-ink-muted tabular-nums">
                                {verifiedRecords} of {records.length} verified
                            </span>
                        )}
                    </div>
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
                <section className="flex flex-col gap-1.5 text-ui">
                    <h3 className="m-0 text-ui font-semibold text-ink-muted">Watch your reputation</h3>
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
                <Notice tone="warn" className="text-warn">
                    Mail from this address isn’t signed by {domain}, so strict inboxes may filter it. Add {domain} as a
                    domain to sign it yourself, send from any address there and receive too.
                </Notice>
            )}

            {deleting && (
                <DeleteIdentity
                    identity={identity}
                    senders={senders.map((sender) => `${sender.local_part}@`)}
                    campaigns={campaigns}
                    records={records.length}
                    receives={receives !== null}
                    onDelete={() => router.delete(href)}
                    onClose={() => setDeleting(false)}
                />
            )}
        </Drawer>
    );
}

// A setup that hasn't verified the DKIM records within this long most likely wasn't approved at the provider.
const setupGrace = 15 * 60 * 1000;

/** Domain Connect: the provider publishes the records once the owner approves them there, in a new tab. */
function ConnectProvider({
    href,
    identity,
    provider,
    records,
}: {
    href: string;
    identity: Identity;
    provider: string;
    records: Selected['records'];
}) {
    const [error, setError] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);
    const started = identity.dns_setup_started_at ? new Date(identity.dns_setup_started_at).getTime() : null;
    const dkimMissing = records.some((record) => record.purpose === 'dkim' && record.status !== 'verified');
    const stuck =
        started !== null && (identity.status === 'failed' || (dkimMissing && Date.now() - started > setupGrace));

    const fallbackError = `Couldn’t finish with ${provider}. Try again, or add the records below.`;

    const connect = () => {
        // Opened before the request so the browser treats it as the click's own tab, not a pop-up.
        const tab = window.open('', '_blank');
        setBusy(true);
        setError(null);
        router.post(
            `${href}/dns-setups`,
            {},
            {
                preserveScroll: true,
                onSuccess: (page) => {
                    const url = page.flash.dns_setup_url;
                    if (tab && url) {
                        tab.opener = null;
                        tab.location.href = url;
                    } else {
                        tab?.close();
                    }
                },
                onError: (errors) => {
                    tab?.close();
                    setError(errors.dns_setup ?? fallbackError);
                },
                onFinish: () => setBusy(false),
            },
        );
    };

    if (error || stuck) {
        return (
            <Notice
                tone="warn"
                action={
                    <Button size="sm" onClick={connect} disabled={busy}>
                        Try again ↗
                    </Button>
                }
            >
                {error ?? fallbackError}
            </Notice>
        );
    }
    if (started !== null) {
        return (
            <Notice
                tone="info"
                action={
                    <button
                        type="button"
                        onClick={connect}
                        disabled={busy}
                        className="cursor-pointer border-0 bg-transparent p-0 text-ui font-semibold underline"
                    >
                        Open {provider} again
                    </button>
                }
            >
                Finish in the {provider} tab. We’ll check automatically.
            </Notice>
        );
    }

    return (
        <Notice
            tone="info"
            action={
                <Button size="sm" onClick={connect} disabled={busy}>
                    Connect {provider} ↗
                </Button>
            }
        >
            Your domain is on {provider}. Connect it and we’ll add these records for you.
        </Notice>
    );
}

function checkLabel(status: Identity['status'], isDomain: boolean, checkNow: boolean) {
    if (status === 'failed') {
        return 'Check again';
    }
    if (checkNow) {
        return 'Check DNS now';
    }

    return isDomain ? 'Add records and verify' : 'I clicked the link';
}

function lead(identity: Identity, records: number, inboxes: Props['inboxes'], provider: string | null, found: boolean) {
    if (identity.imported) {
        return identity.status === 'verified'
            ? `Imported from your AWS account. Sesame sends from it, ${identity.receives_directly ? 'receives its email' : 'can receive at its in. sub-domain'}, and follows its status, but never changes or deletes it in AWS.`
            : 'Imported from your AWS account. SES hasn’t verified it yet: finish its setup in the AWS console and Sesame keeps checking.';
    }
    if (identity.kind === 'email') {
        return identity.status === 'verified'
            ? 'Only this exact address can send. Single addresses can’t receive.'
            : 'We emailed a confirmation link to this address. Once someone clicks it, it can send. The link expires 24 hours after it was sent.';
    }
    if (identity.status !== 'verified') {
        if (found) {
            return `${identity.name} can’t send yet until AWS confirms its records. Receiving can be set up once it sends.`;
        }
        if (provider) {
            return identity.dns_setup_started_at
                ? `${identity.name} can’t send yet. Once you approve the records at ${provider}, Sesame verifies it on its own. Receiving can be set up once it sends.`
                : `${identity.name} can’t send yet. Connect ${provider} and it adds the records for you, or add them yourself below. Receiving can be set up once it sends.`;
        }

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

    if (identity.kind === 'domain' && identity.dns_found_at) {
        return 'Records found, waiting for AWS';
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

function Senders({ href, domain, senders }: { href: string; domain: string; senders: Selected['senders'] }) {
    return (
        <section className="flex flex-col gap-2">
            <h3 className="m-0 text-ui font-semibold text-ink-muted">Addresses in use</h3>
            {senders.length > 0 && (
                <div className="flex flex-wrap gap-2">
                    {senders.map((sender) => (
                        <span
                            key={sender.id}
                            className="inline-flex h-8 items-center gap-1.5 rounded-full border border-line bg-surface pr-1.5 pl-3 text-ui font-semibold"
                        >
                            {sender.local_part}@{domain}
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
                        </span>
                    ))}
                </div>
            )}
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
                            <div className="flex h-9 items-center rounded-lg border border-line bg-surface pr-2.5 font-mono text-ui">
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
        </section>
    );
}

function DeleteIdentity({
    identity,
    senders,
    campaigns,
    records,
    receives,
    onDelete,
    onClose,
}: {
    identity: Identity;
    senders: string[];
    campaigns: Selected['campaigns'];
    records: number;
    receives: boolean;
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
        receives && {
            title: `Receiving at ${identity.receives_directly ? '' : 'in.'}${identity.name} stops`,
            detail: identity.receives_directly
                ? 'Sesame removes its receiving rule from your AWS account. Change the domain’s MX record yourself.'
                : `Sesame removes its receiving rule and in.${identity.name} from your AWS account.`,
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
            <ul className="m-0 flex list-none flex-col rounded-control border border-line p-0">
                {effects.map((effect) => (
                    <li key={effect.title} className="border-b border-divider px-3 py-2.5 last:border-b-0">
                        <b className="block text-ui">{effect.title}</b>
                        <span className="text-xs text-ink-muted">{effect.detail}</span>
                    </li>
                ))}
            </ul>
            <Field
                label={
                    <>
                        Type <code className="rounded bg-fill px-1 font-mono text-ink">{identity.name}</code> to confirm
                    </>
                }
                mono
                autoFocus
                autoCapitalize="none"
                spellCheck={false}
                value={typed}
                onChange={(event) => setTyped(event.target.value)}
            />
        </Dialog>
    );
}
