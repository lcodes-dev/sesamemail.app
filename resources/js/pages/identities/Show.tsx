import { Form, router, usePage, usePoll } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import IdentityStatus from '@/components/IdentityStatus';
import Modal from '@/components/Modal';
import RecordTable, { type DnsRecord } from '@/components/RecordTable';
import AppLayout from '@/layouts/AppLayout';
import type { Identity } from '@/types';

interface Props {
    identity: Identity;
    records: (DnsRecord & { purpose: 'dkim' | 'mail_from_mx' | 'mail_from_spf' | 'dmarc' })[];
    senders: { id: string; local_part: string; reply_to: string | null }[];
    configuration_set: string | null;
    can_manage: boolean;
}

const purposes = { dkim: 'DKIM', mail_from_mx: 'MAIL FROM', mail_from_spf: 'SPF', dmarc: 'DMARC' };
const time = new Intl.DateTimeFormat('en', { dateStyle: 'medium', timeStyle: 'short' });

export default function Show({ identity, records, senders, configuration_set, can_manage }: Props) {
    const { workspace } = usePage().props;
    const waiting = identity.status === 'pending' || identity.status === 'verifying';
    const isDomain = identity.kind === 'domain';
    const [deleting, setDeleting] = useState(false);

    const { start, stop } = usePoll(5000, { only: ['identity', 'records'] }, { autoStart: waiting });
    useEffect(() => (waiting ? start() : stop()), [waiting, start, stop]);

    if (!workspace) {
        return null;
    }

    const base = `/w/${workspace.slug}`;
    const domain = `${base}/identities/${identity.id}`;

    const check = () => router.post(`${domain}/dns-checks`, {}, { preserveScroll: true });

    return (
        <AppLayout title={identity.name} parent={{ label: 'Domains & senders', href: `${base}/identities` }}>
            <div className="mb-[22px] flex flex-wrap items-end justify-between gap-4">
                <div>
                    <div className="flex items-center gap-2.5">
                        <h1 className="m-0">{identity.name}</h1>
                        <IdentityStatus status={identity.status} />
                    </div>
                    <p className="mt-1 text-ink-muted">
                        {isDomain ? 'Domain identity' : 'Email address'} in{' '}
                        <span className="font-mono">{identity.region}</span>
                        {identity.verified_at && ` · verified ${time.format(new Date(identity.verified_at))}`}
                    </p>
                </div>
                {can_manage && identity.status !== 'verified' && (
                    <Button onClick={check}>
                        {identity.status === 'failed' ? 'Check again' : isDomain ? 'Check DNS now' : 'Check status'}
                    </Button>
                )}
            </div>

            {identity.status === 'failed' && identity.last_error && (
                <div className="mb-4 rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">{identity.last_error}</div>
            )}
            {waiting && (
                <div className="mb-4 flex flex-wrap gap-x-2 rounded-lg bg-warn-bg px-3.5 py-3 text-[13px] text-warn">
                    {isDomain ? (
                        <>
                            <span className="font-semibold">DNS not detected yet.</span>
                            <span>
                                Add these {records.length} records at your DNS provider. Sesame keeps checking
                                {identity.next_check_at &&
                                    ` (next check ${time.format(new Date(identity.next_check_at))})`}
                                ; propagation usually takes a few minutes.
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

            <div className="flex flex-col gap-4">
                {isDomain && (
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

                <div className="grid grid-cols-[repeat(auto-fit,minmax(320px,1fr))] gap-4">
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
                                    Delete {isDomain ? 'domain' : 'email'} identity
                                </Button>
                            </div>
                        )}
                    </Card>
                </div>
            </div>

            {deleting && (
                <Modal
                    title={`Delete ${identity.name}?`}
                    description={`This also deletes the identity from SES in ${identity.region}, so nothing can send from it.`}
                    onClose={() => setDeleting(false)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setDeleting(false)}>
                                Cancel
                            </Button>
                            <Button variant="danger" onClick={() => router.delete(domain)}>
                                Delete identity
                            </Button>
                        </>
                    }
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
                                <div className="flex h-[34px] items-center rounded-control border border-field bg-surface pr-2.5 font-mono text-[13px]">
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
