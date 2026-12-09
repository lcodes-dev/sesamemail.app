import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import { Question } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import IdentityStatus from '@/components/IdentityStatus';
import Menu from '@/components/Menu';
import PageHeader from '@/components/PageHeader';
import AppLayout from '@/layouts/AppLayout';
import { day, number, regionName } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { Identity } from '@/types';

type Row = Identity & { senders_count: number };
type Region = { region: string; production: boolean };

interface Props {
    identities: Row[];
    sent: Record<string, number>;
    regions: Region[];
    can_manage: boolean;
}

const domainPattern = /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?$/;
const addressPattern = /^[a-z0-9.!#$%&'*+/=?^_`{|}~-]+@(.+)$/;
const freeInboxes = /^(gmail|googlemail|yahoo|outlook|hotmail|live|icloud|me|aol|proton|protonmail|gmx)\./;

export default function Index({ identities, sent, regions, can_manage }: Props) {
    const workspace = useWorkspace();
    const requested = useQuery().get('add');
    const canAdd = can_manage && regions.length > 0;
    const [adding, setAdding] = useState(canAdd && requested !== null);
    const waitingFirst = (rows: Row[]) =>
        rows.toSorted((a, b) => Number(a.status === 'verified') - Number(b.status === 'verified'));
    const domains = identities.filter((identity) => identity.kind === 'domain');
    const verifiedDomain = domains.find((identity) => identity.status === 'verified')?.name;

    return (
        <AppLayout title="Senders">
            <PageHeader
                title="Senders"
                description={
                    regions.length > 0
                        ? 'Domains and single addresses you can send from. Select one to see its details.'
                        : 'You can add senders once a region has finished setting up.'
                }
                actions={
                    canAdd && (
                        <>
                            <ButtonLink href={`${workspace.base}/identity-imports`} variant="secondary">
                                Import from AWS
                            </ButtonLink>
                            <Button onClick={() => setAdding(true)}>Add sender</Button>
                        </>
                    )
                }
            />

            <div className="flex flex-col gap-3">
                <Card title="Domains" description="Any address at the domain, signed with your DKIM" flush>
                    <Senders
                        heading="Domain"
                        rows={waitingFirst(domains)}
                        sent={sent}
                        canManage={can_manage}
                        empty="No domains yet."
                    />
                </Card>
                <Card title="Email addresses" description="Just that address, verified by email with no DNS" flush>
                    <Senders
                        heading="Address"
                        rows={waitingFirst(identities.filter((identity) => identity.kind === 'email'))}
                        sent={sent}
                        canManage={can_manage}
                        empty="No single addresses yet."
                    />
                </Card>
            </div>

            {adding && (
                <AddSender
                    regions={regions}
                    home={workspace.home_region}
                    base={workspace.base}
                    domain={verifiedDomain}
                    initial={requested && domainPattern.test(requested) ? requested : ''}
                    onClose={() => setAdding(false)}
                />
            )}
        </AppLayout>
    );
}

function Senders({
    heading,
    rows,
    sent,
    canManage,
    empty,
}: {
    heading: string;
    rows: Row[];
    sent: Props['sent'];
    canManage: boolean;
    empty: string;
}) {
    const { base } = useWorkspace();

    if (rows.length === 0) {
        return <p className="m-0 px-3.5 py-4 text-ink-muted">{empty}</p>;
    }

    return (
        <table className="data-table table-fixed">
            <thead>
                <tr>
                    <th className="w-[45%] max-sm:w-auto">{heading}</th>
                    <th>Status</th>
                    <th className="w-28 max-sm:hidden">Region</th>
                    <th className="w-24 max-sm:hidden">Added</th>
                    <th className="w-12" aria-label="Actions" />
                </tr>
            </thead>
            <tbody>
                {rows.map((identity) => {
                    const href = `${base}/identities/${identity.id}`;
                    const waiting = identity.status !== 'verified';
                    const isDomain = identity.kind === 'domain';
                    const resend = () => router.post(`${href}/resends`, {}, { preserveScroll: true });

                    return (
                        <tr
                            key={identity.id}
                            onClick={() => router.visit(href)}
                            className={`cursor-pointer hover:bg-fill ${waiting ? 'shadow-[inset_3px_0_0_var(--color-warn)]' : ''}`}
                        >
                            <td>
                                <Link
                                    href={href}
                                    onClick={(event) => event.stopPropagation()}
                                    className="block truncate font-semibold text-ink no-underline"
                                >
                                    {identity.name}
                                </Link>
                                <small className="block truncate text-xs text-ink-muted">
                                    {usage(identity, sent[identity.id] ?? 0)}
                                </small>
                            </td>
                            <td>
                                <span className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                                    <IdentityStatus status={identity.status} />
                                    {waiting &&
                                        canManage &&
                                        !identity.imported &&
                                        (isDomain ? (
                                            <Link href={href} className="text-[13px] font-semibold text-ink">
                                                View DNS records
                                            </Link>
                                        ) : (
                                            <button
                                                type="button"
                                                onClick={(event) => {
                                                    event.stopPropagation();
                                                    resend();
                                                }}
                                                className="cursor-pointer border-0 bg-transparent p-0 text-[13px] font-semibold text-ink underline"
                                            >
                                                Resend email
                                            </button>
                                        ))}
                                </span>
                            </td>
                            <td className="max-sm:hidden">
                                <code className="font-mono text-[12.5px]">{identity.region}</code>
                            </td>
                            <td className="text-ink-muted max-sm:hidden">{day(identity.created_at)}</td>
                            <td onClick={(event) => event.stopPropagation()}>
                                {canManage && (
                                    <Menu
                                        label={`Actions for ${identity.name}`}
                                        items={[
                                            {
                                                label: isDomain ? 'View DNS records' : 'View details',
                                                onSelect: () => router.visit(href),
                                            },
                                            ...(waiting && !isDomain && !identity.imported
                                                ? [{ label: 'Resend email', onSelect: resend }]
                                                : []),
                                            {
                                                label: isDomain ? 'Delete domain' : 'Delete address',
                                                onSelect: () => router.visit(`${href}?delete=1`),
                                                danger: true,
                                            },
                                        ]}
                                    />
                                )}
                            </td>
                        </tr>
                    );
                })}
            </tbody>
        </table>
    );
}

function usage(identity: Row, sent: number) {
    const volume = sent > 0 ? `${number(sent)} sent in 30 days` : 'nothing sent yet';
    if (identity.kind === 'email') {
        return volume.charAt(0).toUpperCase() + volume.slice(1);
    }

    return `${identity.senders_count} address${identity.senders_count === 1 ? '' : 'es'} · ${volume}`;
}

function AddSender({
    regions,
    home,
    base,
    domain,
    initial,
    onClose,
}: {
    regions: Region[];
    home: string;
    base: string;
    domain?: string;
    initial: string;
    onClose: () => void;
}) {
    const form = useForm({
        name: initial,
        region: regions.some(({ region }) => region === home) ? home : regions[0].region,
    });
    const [choosingRegion, setChoosingRegion] = useState(false);
    const value = form.data.name.trim().toLowerCase();
    const address = value.match(addressPattern);
    const host = address ? address[1] : value;
    const valid = value !== '' && domainPattern.test(host);
    const freeInbox = address && valid && freeInboxes.test(host) ? host : null;
    const suggestion = domain && `${value.split('@')[0].split('.')[0]}@${domain}`;
    const region = regions.find(({ region }) => region === form.data.region) ?? regions[0];
    const submit = () => valid && form.post(`${base}/identities`);

    return (
        <Drawer
            title="Add a sender"
            onClose={onClose}
            footer={
                <>
                    <span className="text-[13px] text-ink-muted">
                        {!valid
                            ? 'Enter a domain or an address to continue'
                            : freeInbox
                              ? 'You can still add it; it’ll be confirmed by email'
                              : address
                                ? `Opens ${value} and emails it a link`
                                : `Opens ${value} with its DNS records`}
                    </span>
                    <Button onClick={submit} disabled={!valid || form.processing}>
                        Add sender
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
                <Question title="What do you want to send from?" lead="A whole domain, or just one address." />

                <label className="flex flex-col gap-1.5">
                    <span className="text-[13px] font-semibold">Domain or email address</span>
                    <input
                        autoFocus
                        inputMode="email"
                        autoCapitalize="none"
                        spellCheck={false}
                        value={form.data.name}
                        onChange={(event) => form.setData('name', event.target.value)}
                        aria-invalid={value !== '' && !valid}
                        className="h-11 rounded-lg border border-line bg-surface px-3 text-base outline-none focus:border-primary aria-invalid:border-bad sm:text-sm"
                    />
                </label>
                <div className="-mt-1.5 flex flex-col gap-2 text-[13px]">
                    {form.errors.name ? (
                        <span className="font-semibold text-bad">{form.errors.name}</span>
                    ) : value === '' ? null : !valid ? (
                        <span className="font-semibold text-bad">
                            That’s not a domain or an email address. Add its ending, like{' '}
                            <code className="font-mono">acme.io</code>, or a full address, like{' '}
                            <code className="font-mono">billing@acme.io</code>.
                        </span>
                    ) : address ? (
                        <span className="font-semibold">Single address: only {value} can send</span>
                    ) : (
                        <span className="font-semibold text-ok">Domain: any address @{value} can send</span>
                    )}
                    {!freeInbox && (
                        <span className="text-ink-muted">
                            A <b className="text-ink">domain</b> needs a few DNS records, which you’ll add on its page.
                            An <b className="text-ink">address</b> (with an @) is confirmed with one click in an email.
                        </span>
                    )}
                </div>

                {freeInbox && (
                    <div className="rounded-[10px] bg-warn-bg px-3.5 py-3 text-[13px]">
                        <b className="block">
                            {freeInbox.charAt(0).toUpperCase() + freeInbox.split('.')[0].slice(1)} addresses usually
                            land in spam
                        </b>
                        <p className="mt-1 mb-2 text-ink-muted">
                            {freeInbox} doesn’t let other servers send as @{freeInbox}, so mail sent from it through SES
                            fails DMARC at most providers. Use an address on your own domain
                            {suggestion && `, like ${suggestion}`}.
                        </p>
                        <span className="flex flex-wrap gap-x-4 font-semibold">
                            {suggestion && (
                                <button
                                    type="button"
                                    className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                                    onClick={() => form.setData('name', suggestion)}
                                >
                                    Use {suggestion}
                                </button>
                            )}
                            <button
                                type="button"
                                className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                                onClick={() => form.setData('name', '')}
                            >
                                Add a domain instead
                            </button>
                        </span>
                    </div>
                )}

                <div className="rounded-[10px] border border-line bg-surface px-3.5 py-2.5 text-[13px]">
                    <div className="flex items-center gap-2">
                        <span>
                            Sends from <code className="font-mono">{region.region}</code>
                            <span className="text-ink-muted">
                                {' '}
                                · {regionName(region.region)}, {region.production ? 'production' : 'sandbox'}
                            </span>
                        </span>
                        {regions.length > 1 && (
                            <button
                                type="button"
                                onClick={() => setChoosingRegion(!choosingRegion)}
                                className="ml-auto cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink"
                            >
                                {choosingRegion ? 'Done' : 'Change'}
                            </button>
                        )}
                    </div>
                    {choosingRegion && (
                        <div className="mt-2.5 flex flex-wrap gap-1.5">
                            {regions.map(({ region }) => (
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
                    )}
                    {form.errors.region && <span className="text-xs text-bad">{form.errors.region}</span>}
                </div>
            </form>
        </Drawer>
    );
}
