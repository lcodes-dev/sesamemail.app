import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import IdentityStatus from '@/components/IdentityStatus';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { useWorkspace } from '@/lib/hooks';
import type { Identity } from '@/types';

type Kind = Identity['kind'];

interface Props {
    identities: (Identity & { senders_count: number })[];
    regions: string[];
    can_manage: boolean;
}

const added = new Intl.DateTimeFormat('en', { day: 'numeric', month: 'short', year: 'numeric' });

export default function Index({ identities, regions, can_manage }: Props) {
    const workspace = useWorkspace();
    const requested = new URLSearchParams(usePage().url.split('?')[1]).get('add');
    const canAdd = can_manage && regions.length > 0;
    const [adding, setAdding] = useState<Kind | null>(
        canAdd && (requested === 'domain' || requested === 'email') ? requested : null,
    );
    const domains = identities.filter((identity) => identity.kind === 'domain');
    const addresses = identities.filter((identity) => identity.kind === 'email');
    const waiting = addresses.filter((identity) => identity.status !== 'verified').length;
    const open = (identity: Identity) => router.visit(`${workspace.base}/identities/${identity.id}`);

    return (
        <AppLayout title="Senders">
            <PageHeader
                title="Senders"
                description={
                    regions.length > 0
                        ? 'Domains and single addresses you can send from. Select one to see its details.'
                        : 'You can add senders once a region has finished setting up.'
                }
                actions={canAdd && <Button onClick={() => setAdding('domain')}>Add sender</Button>}
            />

            <div className="flex flex-col gap-3">
                <Card title="Domains" description="Any address at the domain · signed with your DKIM" flush>
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Domain</th>
                                <th>Status</th>
                                <th className="max-sm:hidden">Region</th>
                                <th className="text-right!">Addresses in use</th>
                                <th className="max-sm:hidden">Added</th>
                            </tr>
                        </thead>
                        <tbody>
                            {domains.map((identity) => (
                                <tr
                                    key={identity.id}
                                    onClick={() => open(identity)}
                                    className="cursor-pointer hover:bg-fill"
                                >
                                    <td>
                                        <Name identity={identity} />
                                    </td>
                                    <td>
                                        <IdentityStatus status={identity.status} />
                                    </td>
                                    <td className="max-sm:hidden">
                                        <code className="font-mono text-[12.5px]">{identity.region}</code>
                                    </td>
                                    <td className="text-right tabular-nums">{identity.senders_count}</td>
                                    <td className="text-ink-muted max-sm:hidden">
                                        {added.format(new Date(identity.created_at))}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {domains.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No domains yet.</p>}
                </Card>

                <Card
                    title={
                        <>
                            Email addresses
                            {waiting > 0 && <Pill tone="warn">{waiting} waiting</Pill>}
                        </>
                    }
                    description="Just that address · verified by email, no DNS"
                    flush
                >
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Address</th>
                                <th>Status</th>
                                <th className="max-sm:hidden">Region</th>
                                <th className="max-sm:hidden">Added</th>
                            </tr>
                        </thead>
                        <tbody>
                            {addresses.map((identity) => (
                                <tr
                                    key={identity.id}
                                    onClick={() => open(identity)}
                                    className="cursor-pointer hover:bg-fill"
                                >
                                    <td>
                                        <Name identity={identity} />
                                    </td>
                                    <td>
                                        <IdentityStatus status={identity.status} />
                                    </td>
                                    <td className="max-sm:hidden">
                                        <code className="font-mono text-[12.5px]">{identity.region}</code>
                                    </td>
                                    <td className="text-ink-muted max-sm:hidden">
                                        {added.format(new Date(identity.created_at))}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {addresses.length === 0 && (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">No single addresses yet.</p>
                    )}
                </Card>
            </div>

            {adding && (
                <AddSender
                    kind={adding}
                    onKind={setAdding}
                    regions={regions}
                    home={workspace.home_region}
                    base={workspace.base}
                    onClose={() => setAdding(null)}
                />
            )}
        </AppLayout>
    );
}

function Name({ identity }: { identity: Identity }) {
    const { base } = useWorkspace();

    return (
        <Link
            href={`${base}/identities/${identity.id}`}
            onClick={(event) => event.stopPropagation()}
            className="font-semibold text-ink no-underline"
        >
            {identity.name}
        </Link>
    );
}

function AddSender({
    kind,
    onKind,
    regions,
    home,
    base,
    onClose,
}: {
    kind: Kind;
    onKind: (kind: Kind) => void;
    regions: string[];
    home: string;
    base: string;
    onClose: () => void;
}) {
    const form = useForm({ name: '', email: '', region: regions.includes(home) ? home : regions[0] });
    const submit = () =>
        form.post(kind === 'domain' ? `${base}/identities` : `${base}/email-identities`, { onSuccess: onClose });

    return (
        <Drawer
            title="Add a sender"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        {kind === 'domain' ? 'Create domain' : 'Send verification email'}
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
                <Question
                    title="What do you want to send from?"
                    lead="AWS can verify a whole domain or a single address."
                />
                <div className="grid gap-2">
                    <Choice
                        selected={kind === 'domain'}
                        onSelect={() => onKind('domain')}
                        title="A domain (recommended)"
                        detail="Any address @yourdomain.com can send. Needs a few DNS records; best deliverability."
                    />
                    <Choice
                        selected={kind === 'email'}
                        onSelect={() => onKind('email')}
                        title="A single email address"
                        detail="Only that address can send. Verified with one click in an email; no DNS needed."
                    />
                </div>

                {kind === 'domain' ? (
                    <Field
                        label="Domain"
                        placeholder="acme.io"
                        mono
                        autoFocus
                        value={form.data.name}
                        onChange={(event) => form.setData('name', event.target.value)}
                        error={form.errors.name}
                        hint="The part after the @ in your From address."
                    />
                ) : (
                    <>
                        <Field
                            label="Email address"
                            type="email"
                            inputMode="email"
                            placeholder="hello@acme.io"
                            autoFocus
                            value={form.data.email}
                            onChange={(event) => form.setData('email', event.target.value)}
                            error={form.errors.email}
                            hint="AWS sends a verification link to this inbox, so you need to be able to read it."
                        />
                        {/@(gmail|yahoo|outlook|hotmail|icloud)\./i.test(form.data.email) && (
                            <p className="m-0 rounded-[9px] bg-warn-bg px-2.5 py-2 text-[13px] font-semibold text-warn">
                                Mail from free inboxes like this one is often rejected or sent to spam, because AWS
                                can’t sign it for that domain. Use an address at your own domain if you can.
                            </p>
                        )}
                    </>
                )}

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
            </form>
        </Drawer>
    );
}

function Question({ title, lead }: { title: string; lead: string }) {
    return (
        <div>
            <h3 className="m-0 font-display text-xl leading-tight font-extrabold tracking-[-0.02em]">{title}</h3>
            <p className="mt-1.5 mb-0 text-ink-muted">{lead}</p>
        </div>
    );
}

function Choice({
    selected,
    onSelect,
    title,
    detail,
}: {
    selected: boolean;
    onSelect: () => void;
    title: string;
    detail: string;
}) {
    return (
        <button
            type="button"
            aria-pressed={selected}
            onClick={onSelect}
            className="flex cursor-pointer items-start gap-2.5 rounded-[10px] border border-line bg-surface px-3 py-2.5 text-left text-ink aria-pressed:border-ink aria-pressed:shadow-[inset_0_0_0_1px_var(--color-ink)]"
        >
            <span
                className={`mt-0.5 size-3.5 flex-none rounded-full ${selected ? 'border-4 border-ink' : 'border-[1.5px] border-ink-muted'}`}
            />
            <span>
                <b className="block font-semibold">{title}</b>
                <span className="text-[12.5px] text-ink-muted">{detail}</span>
            </span>
        </button>
    );
}
