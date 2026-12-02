import { Link, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Field from '@/components/Field';
import Modal from '@/components/Modal';
import IdentityStatus from '@/components/IdentityStatus';
import type { DnsRecord } from '@/components/RecordTable';
import AppLayout from '@/layouts/AppLayout';
import type { Identity } from '@/types';

interface Props {
    identities: (Identity & { dns_records: DnsRecord[]; senders_count: number })[];
    regions: string[];
    can_manage: boolean;
}

const columns = 'grid-cols-[minmax(200px,1.6fr)_110px_120px_minmax(190px,1.2fr)_80px_110px]';

const added = new Intl.DateTimeFormat('en', { day: 'numeric', month: 'short', year: 'numeric' });

export default function Index({ identities, regions, can_manage }: Props) {
    const { workspace } = usePage().props;
    const [adding, setAdding] = useState<'domain' | 'email' | null>(null);

    if (!workspace) {
        return null;
    }

    const base = `/w/${workspace.slug}`;
    const ready = regions.length > 0;

    return (
        <AppLayout title="Domains & senders">
            <div className="mb-[22px] flex flex-wrap items-end justify-between gap-4">
                <div>
                    <h1 className="m-0">Domains &amp; senders</h1>
                    <p className="mt-1 max-w-[640px] text-ink-muted">
                        {ready
                            ? 'Verify the domains you send from. Sesame creates the SES identity, Easy DKIM and a custom MAIL FROM; you publish the DNS records.'
                            : 'Domains can be added once a region has finished setting up.'}
                    </p>
                </div>
                {can_manage && ready && (
                    <div className="flex gap-2">
                        <Button variant="secondary" onClick={() => setAdding('email')}>
                            Verify an email address
                        </Button>
                        <Button onClick={() => setAdding('domain')}>Add domain</Button>
                    </div>
                )}
            </div>

            <div className="overflow-x-auto rounded-[10px] border border-line bg-surface">
                <div className="min-w-[820px]">
                    <div
                        className={`grid ${columns} gap-3 border-b border-line bg-page px-4 py-2.5 text-xs font-medium text-ink-muted`}
                    >
                        <span>Domain</span>
                        <span>Region</span>
                        <span>Status</span>
                        <span>Authentication</span>
                        <span>Senders</span>
                        <span>Added</span>
                    </div>
                    {identities.length === 0 && (
                        <p className="m-0 px-4 py-6 text-center text-[13px] text-ink-muted">No domains yet.</p>
                    )}
                    {identities.map((identity) => (
                        <Link
                            key={identity.id}
                            href={`${base}/identities/${identity.id}`}
                            className={`grid ${columns} items-center gap-3 border-b border-divider px-4 py-3 text-[13px] text-ink no-underline last:border-b-0 hover:bg-subtle hover:no-underline`}
                        >
                            <span className="truncate font-medium">{identity.name}</span>
                            <span className="font-mono text-xs text-ink-muted">{identity.region}</span>
                            <span>
                                <IdentityStatus status={identity.status} />
                            </span>
                            <span className="flex flex-wrap gap-x-3 gap-y-1 text-xs">
                                {identity.kind === 'email' ? (
                                    <span className="text-ink-muted">Email address</span>
                                ) : (
                                    checks(identity).map((check) => (
                                        <span key={check.label} className="inline-flex items-center gap-1">
                                            <span className={check.ok ? 'text-ok' : 'text-ink-muted'}>
                                                {check.ok ? '✓' : '○'}
                                            </span>
                                            <span className="text-ink-muted">{check.label}</span>
                                        </span>
                                    ))
                                )}
                            </span>
                            <span className="tabular-nums">
                                {identity.kind === 'domain' ? identity.senders_count : '—'}
                            </span>
                            <span className="text-xs text-ink-muted">
                                {added.format(new Date(identity.created_at))}
                            </span>
                        </Link>
                    ))}
                </div>
            </div>

            {adding && (
                <AddIdentity
                    kind={adding}
                    regions={regions}
                    home={workspace.home_region}
                    base={base}
                    onClose={() => setAdding(null)}
                />
            )}
        </AppLayout>
    );
}

function AddIdentity({
    kind,
    regions,
    home,
    base,
    onClose,
}: {
    kind: 'domain' | 'email';
    regions: string[];
    home: string;
    base: string;
    onClose: () => void;
}) {
    const form = useForm({ name: '', email: '', region: regions.includes(home) ? home : regions[0] });
    const submit = () =>
        form.post(kind === 'domain' ? `${base}/identities` : `${base}/email-identities`, { onSuccess: onClose });

    return (
        <Modal
            title={kind === 'domain' ? 'Add a domain' : 'Verify an email address'}
            description={
                kind === 'domain'
                    ? "You'll get six DNS records to publish. Sesame checks for them automatically."
                    : 'SES emails a verification link to this address. Use this when you can’t change DNS.'
            }
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        {kind === 'domain' ? 'Add domain' : 'Send verification email'}
                    </Button>
                </>
            }
        >
            <form
                className="flex flex-col gap-3.5"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                {kind === 'domain' ? (
                    <Field
                        label="Domain"
                        placeholder="acme.io"
                        mono
                        autoFocus
                        value={form.data.name}
                        onChange={(event) => form.setData('name', event.target.value)}
                        error={form.errors.name}
                    />
                ) : (
                    <Field
                        label="Email address"
                        type="email"
                        placeholder="hello@acme.io"
                        autoFocus
                        value={form.data.email}
                        onChange={(event) => form.setData('email', event.target.value)}
                        error={form.errors.email}
                    />
                )}
                <label className="flex flex-col gap-1.5 text-[13px] font-medium">
                    Region
                    <select
                        className="h-[34px] rounded-control border border-field bg-surface px-2.5 font-mono text-[13px] font-normal"
                        value={form.data.region}
                        onChange={(event) => form.setData('region', event.target.value)}
                    >
                        {regions.map((region) => (
                            <option key={region} value={region}>
                                {region}
                            </option>
                        ))}
                    </select>
                    {form.errors.region && <span className="text-xs font-normal text-bad">{form.errors.region}</span>}
                </label>
            </form>
        </Modal>
    );
}

function checks(identity: Props['identities'][number]) {
    const published = (purpose: string) => {
        const records = identity.dns_records.filter((record) => record.purpose === purpose);
        return records.length > 0 && records.every((record) => record.status === 'verified');
    };

    return [
        { label: 'DKIM', ok: identity.status === 'verified' || published('dkim') },
        { label: 'SPF', ok: published('mail_from_spf') },
        { label: 'DMARC', ok: published('dmarc') },
        { label: 'MAIL FROM', ok: identity.mail_from_status === 'success' },
    ];
}
