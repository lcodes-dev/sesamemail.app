import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import Drawer from '@/components/Drawer';
import Icon from '@/components/Icon';
import EnableRegion from '@/components/EnableRegion';
import IdentityDrawer, { type Selected } from '@/components/IdentityDrawer';
import Menu from '@/components/Menu';
import PageHeader from '@/components/PageHeader';
import ReceivingRecords from '@/components/ReceivingRecords';
import Pill from '@/components/Pill';
import type { DnsRecord } from '@/components/RecordTable';
import AppLayout from '@/layouts/AppLayout';
import { number, regionName } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { Identity } from '@/types';

type Row = Identity & { senders_count: number };
type Region = { region: string; production: boolean };

interface Address {
    address: string;
    identity_id: string;
    kind: Identity['kind'];
    region: string;
    status: Identity['status'];
    imported: boolean;
    sent: number | null;
    inbox: { id: string; name: string; forwards_to: string | null } | null;
}

interface Receiving {
    id: string;
    name: string;
    status: Identity['status'];
    records: DnsRecord[];
}

interface Props {
    identities: Row[];
    addresses: Address[];
    receiving: Record<string, Receiving>;
    sent: Record<string, number>;
    regions: Region[];
    available: string[];
    account: string | null;
    can_manage: boolean;
    can_manage_aws: boolean;
    selected?: Selected;
}

/** What's being added: a domain or an address, maybe prefilled, maybe in a region it isn't in yet. */
type Adding = { kind: 'domain' | 'address'; initial: string; regions?: Region[] } | null;

const domainPattern = /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?$/;
const addressPattern = /^([a-z0-9.!#$%&'*+/=?^_`{|}~-]+)@(.+)$/;
const freeInboxes = /^(gmail|googlemail|yahoo|outlook|hotmail|live|icloud|me|aol|proton|protonmail|gmx)\./;
const ready = (status: Identity['status']) => status === 'verified';

export default function Index({
    identities,
    addresses,
    receiving,
    sent,
    regions,
    available,
    account,
    can_manage,
    can_manage_aws,
    selected,
}: Props) {
    const workspace = useWorkspace();
    const requested = useQuery().get('add');
    const canAdd = can_manage && regions.length > 0;
    const [adding, setAdding] = useState<Adding>(
        !canAdd || requested === null
            ? null
            : requested === 'address'
              ? { kind: 'address', initial: '' }
              : { kind: 'domain', initial: domainPattern.test(requested) ? requested : '' },
    );
    const [enabling, setEnabling] = useState(useQuery().get('region') !== null && can_manage_aws);
    const otherRegions = (name: string) =>
        regions.filter(
            ({ region }) => !identities.some((identity) => identity.name === name && identity.region === region),
        );
    const actions: Actions = {
        addAddressAt: (domain) => setAdding({ kind: 'address', initial: `@${domain}` }),
        addToRegion: (name, kind) => setAdding({ kind, initial: name, regions: otherRegions(name) }),
        canAddRegion: (name) => canAdd && otherRegions(name).length > 0,
    };
    const [receivingFor, setReceivingFor] = useState<string | null>(null);
    const domains = identities.filter((identity) => identity.kind === 'domain');
    const verifiedDomains = domains.filter((domain) => ready(domain.status));
    const shown = domains.find((domain) => domain.id === receivingFor);

    return (
        <AppLayout title="Addresses">
            <PageHeader
                title="Addresses"
                description={
                    regions.length > 0
                        ? `Domains and addresses ${workspace.name} sends from and receives at`
                        : 'You can add addresses once a region has finished setting up.'
                }
                actions={
                    <>
                        {can_manage_aws && available.length > 0 && (
                            <Button variant="secondary" onClick={() => setEnabling(true)}>
                                <Icon name="plus" className="size-4" />
                                Enable a region
                            </Button>
                        )}
                        {canAdd && (
                            <ButtonLink href={`${workspace.base}/identity-imports`} variant="secondary">
                                Import from AWS
                            </ButtonLink>
                        )}
                    </>
                }
            />

            <div className="flex flex-col gap-3">
                {can_manage && (
                    <NeedsYou
                        identities={identities}
                        domains={domains}
                        receiving={receiving}
                        onReceiving={setReceivingFor}
                    />
                )}

                <Card
                    title="Every address"
                    description={`Whether each address ${workspace.name} uses can send and receive`}
                    actions={
                        canAdd && (
                            <AddButton onClick={() => setAdding({ kind: 'address', initial: '' })}>
                                Add address
                            </AddButton>
                        )
                    }
                    flush
                >
                    <Addresses addresses={addresses} canManage={can_manage} actions={actions} />
                </Card>

                <Card
                    title="Domains"
                    description="Send from any address at these domains"
                    actions={
                        canAdd && (
                            <AddButton onClick={() => setAdding({ kind: 'domain', initial: '' })}>Add domain</AddButton>
                        )
                    }
                    flush
                >
                    <Domains
                        domains={domains}
                        receiving={receiving}
                        sent={sent}
                        canManage={can_manage}
                        onReceiving={setReceivingFor}
                        actions={actions}
                    />
                </Card>
            </div>

            {adding?.kind === 'domain' && (
                <AddDomain
                    regions={adding.regions ?? regions}
                    initial={adding.initial}
                    onClose={() => setAdding(null)}
                />
            )}
            {adding?.kind === 'address' && (
                <AddAddress
                    regions={adding.regions ?? regions}
                    domains={adding.regions ? [] : verifiedDomains}
                    initial={adding.initial}
                    onClose={() => setAdding(null)}
                />
            )}
            {enabling && (
                <EnableRegion
                    account={account}
                    available={available}
                    enabled={regions.map(({ region }) => region)}
                    onClose={() => setEnabling(false)}
                />
            )}
            {shown && receiving[shown.id] && (
                <ReceiveEmail domain={shown} receiving={receiving[shown.id]} onClose={() => setReceivingFor(null)} />
            )}
            {selected && (
                <IdentityDrawer
                    key={selected.identity.id}
                    {...selected}
                    inboxes={addresses
                        .filter((address) => address.identity_id === selected.identity.id && address.inbox)
                        .map((address) => ({
                            local_part: address.address.split('@')[0],
                            inbox: address.inbox?.name ?? '',
                        }))}
                    receives={receiving[selected.identity.id]?.status ?? null}
                    canManage={can_manage}
                />
            )}
        </AppLayout>
    );
}

interface Actions {
    addAddressAt: (domain: string) => void;
    addToRegion: (name: string, kind: 'domain' | 'address') => void;
    canAddRegion: (name: string) => boolean;
}

function RegionCell({ region }: { region: string }) {
    return (
        <span className="flex flex-col">
            <span className="truncate">{regionName(region)}</span>
            <code className="font-mono text-[11.5px] text-ink-muted">{region}</code>
        </span>
    );
}

function AddButton({ onClick, children }: { onClick: () => void; children: string }) {
    return (
        <Button variant="secondary" onClick={onClick}>
            <Icon name="plus" className="size-4" />
            {children}
        </Button>
    );
}

function NeedsYou({
    identities,
    domains,
    receiving,
    onReceiving,
}: {
    identities: Row[];
    domains: Row[];
    receiving: Props['receiving'];
    onReceiving: (id: string) => void;
}) {
    const { base } = useWorkspace();
    const waiting = identities.filter((identity) => !ready(identity.status) && !identity.imported);
    const receivingWaiting = domains.filter((domain) => receiving[domain.id] && !ready(receiving[domain.id].status));
    const count = waiting.length + receivingWaiting.length;

    if (count === 0) {
        return null;
    }

    return (
        <Card
            title={
                <>
                    Needs you
                    <span className="grid h-5 min-w-5 place-items-center rounded-full bg-ink px-1.5 text-[11.5px] text-page">
                        {count}
                    </span>
                </>
            }
            flush
        >
            {waiting.map((identity) => {
                const href = `${base}/identities/${identity.id}`;
                const isDomain = identity.kind === 'domain';

                return (
                    <NeedRow
                        key={identity.id}
                        name={identity.name}
                        detail={
                            identity.status === 'failed'
                                ? 'couldn’t be verified. Check its records and try again.'
                                : isDomain
                                  ? 'can’t send yet. Add its DNS records to finish.'
                                  : 'is waiting for someone to click the link we emailed.'
                        }
                        action={
                            isDomain ? (
                                <ButtonLink href={href} variant="secondary" size="sm">
                                    View DNS records
                                </ButtonLink>
                            ) : (
                                <Button
                                    variant="secondary"
                                    size="sm"
                                    onClick={() => router.post(`${href}/resends`, {}, { preserveScroll: true })}
                                >
                                    Resend email
                                </Button>
                            )
                        }
                    />
                );
            })}
            {receivingWaiting.map((domain) => (
                <NeedRow
                    key={receiving[domain.id].id}
                    name={domain.name}
                    detail="can’t receive email yet. Add its receiving records to finish."
                    action={
                        <Button variant="secondary" size="sm" onClick={() => onReceiving(domain.id)}>
                            View DNS records
                        </Button>
                    }
                />
            ))}
        </Card>
    );
}

function NeedRow({ name, detail, action }: { name: string; detail: string; action: React.ReactNode }) {
    return (
        <div className="flex min-h-12 items-center gap-2.5 border-b border-line px-3.5 py-2 last:border-b-0">
            <span className="size-2 flex-none rounded-full bg-warn" />
            <span className="min-w-0 flex-1">
                <b className="font-semibold">{name}</b> <span className="text-ink-muted">{detail}</span>
            </span>
            {action}
        </div>
    );
}

function Sends({ status, kind }: { status: Identity['status']; kind: Identity['kind'] }) {
    if (ready(status)) {
        return (
            <span className="inline-flex items-center gap-1.5 text-ink-muted">
                <Icon name="check" className="size-3.5 text-ok" />
                Ready
            </span>
        );
    }
    if (status === 'failed') {
        return <Pill tone="bad">Failed</Pill>;
    }

    return <Pill tone="warn">{kind === 'domain' ? 'Waiting for DNS' : 'Waiting for click'}</Pill>;
}

function Addresses({ addresses, canManage, actions }: { addresses: Address[]; canManage: boolean; actions: Actions }) {
    const { base } = useWorkspace();

    if (addresses.length === 0) {
        return (
            <p className="m-0 px-3.5 py-4 text-ink-muted">
                No addresses yet. Any address at a domain below can send; add one to name it or give it an inbox.
            </p>
        );
    }

    return (
        <table className="data-table table-fixed">
            <thead>
                <tr>
                    <th className="w-[36%] max-sm:w-auto">Address</th>
                    <th className="max-md:hidden">Region</th>
                    <th>Sends</th>
                    <th className="max-sm:hidden">Receives</th>
                    <th className="w-12" aria-label="Actions" />
                </tr>
            </thead>
            <tbody>
                {addresses.map((address) => {
                    const href = `${base}/identities/${address.identity_id}`;

                    return (
                        <tr
                            key={address.address}
                            onClick={() => router.visit(href, { preserveScroll: true })}
                            className="cursor-pointer hover:bg-fill"
                        >
                            <td>
                                <b className="block truncate font-semibold">{address.address}</b>
                                <small className="block truncate text-xs text-ink-muted">
                                    {address.inbox?.forwards_to ? (
                                        <>
                                            Forwards to <code className="font-mono">{address.inbox.forwards_to}</code>
                                        </>
                                    ) : address.sent === null ? (
                                        `At ${address.address.split('@')[1]}`
                                    ) : address.sent > 0 ? (
                                        `${number(address.sent)} sent in 30 days`
                                    ) : (
                                        'Nothing sent yet'
                                    )}
                                </small>
                            </td>
                            <td className="max-md:hidden">
                                <RegionCell region={address.region} />
                            </td>
                            <td>
                                <Sends status={address.status} kind={address.kind} />
                            </td>
                            <td className="max-sm:hidden" onClick={(event) => event.stopPropagation()}>
                                {address.inbox ? (
                                    <Link
                                        href={`${base}/inboxes/${address.inbox.id}`}
                                        className="inline-flex items-center gap-2 font-semibold text-ink"
                                    >
                                        <span className="grid size-6 place-items-center rounded-full bg-(--section-inbox)">
                                            <Icon name="inbox" className="size-3.5" />
                                        </span>
                                        {address.inbox.name} inbox
                                    </Link>
                                ) : (
                                    <span className="text-ink-muted">Send only</span>
                                )}
                            </td>
                            <td onClick={(event) => event.stopPropagation()}>
                                {canManage && (
                                    <Menu
                                        label={`Actions for ${address.address}`}
                                        items={[
                                            {
                                                label: address.kind === 'domain' ? 'View domain' : 'View details',
                                                onSelect: () => router.visit(href, { preserveScroll: true }),
                                            },
                                            ...(address.inbox
                                                ? [
                                                      {
                                                          label: 'Inbox settings',
                                                          onSelect: () =>
                                                              router.visit(`${base}/inboxes/${address.inbox?.id}/edit`),
                                                      },
                                                  ]
                                                : []),
                                            ...(address.kind === 'email' && actions.canAddRegion(address.address)
                                                ? [
                                                      {
                                                          label: 'Send from another region',
                                                          onSelect: () =>
                                                              actions.addToRegion(address.address, 'address'),
                                                      },
                                                  ]
                                                : []),
                                            ...(address.kind === 'email'
                                                ? [
                                                      {
                                                          label: 'Delete address',
                                                          onSelect: () =>
                                                              router.visit(`${href}?delete=1`, {
                                                                  preserveScroll: true,
                                                              }),
                                                          danger: true,
                                                      },
                                                  ]
                                                : []),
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

function Domains({
    domains,
    receiving,
    sent,
    canManage,
    onReceiving,
    actions,
}: {
    domains: Row[];
    receiving: Props['receiving'];
    sent: Props['sent'];
    canManage: boolean;
    onReceiving: (id: string) => void;
    actions: Actions;
}) {
    const { base } = useWorkspace();

    if (domains.length === 0) {
        return <p className="m-0 px-3.5 py-4 text-ink-muted">No domains yet.</p>;
    }

    return (
        <table className="data-table table-fixed">
            <thead>
                <tr>
                    <th className="w-[36%] max-sm:w-auto">Domain</th>
                    <th className="max-md:hidden">Region</th>
                    <th>Sends</th>
                    <th className="max-sm:hidden">Receives</th>
                    <th className="w-12" aria-label="Actions" />
                </tr>
            </thead>
            <tbody>
                {domains.map((domain) => {
                    const href = `${base}/identities/${domain.id}`;
                    const volume = sent[domain.id] ?? 0;
                    const receives = receiving[domain.id];
                    const setUp = () =>
                        router.post(
                            `${href}/receiving`,
                            {},
                            { preserveScroll: true, onSuccess: () => onReceiving(domain.id) },
                        );

                    return (
                        <tr
                            key={domain.id}
                            onClick={() => router.visit(href, { preserveScroll: true })}
                            className="cursor-pointer hover:bg-fill"
                        >
                            <td>
                                <Link
                                    href={href}
                                    onClick={(event) => event.stopPropagation()}
                                    className="block truncate font-semibold text-ink no-underline"
                                >
                                    {domain.name}
                                </Link>
                                <small className="block truncate text-xs text-ink-muted">
                                    {volume > 0 ? `${number(volume)} sent in 30 days` : 'Nothing sent yet'}
                                </small>
                            </td>
                            <td className="max-md:hidden">
                                <RegionCell region={domain.region} />
                            </td>
                            <td>
                                <Sends status={domain.status} kind="domain" />
                            </td>
                            <td className="max-sm:hidden" onClick={(event) => event.stopPropagation()}>
                                {receives ? (
                                    ready(receives.status) ? (
                                        <Sends status="verified" kind="domain" />
                                    ) : (
                                        <button
                                            type="button"
                                            onClick={() => onReceiving(domain.id)}
                                            className="cursor-pointer border-0 bg-transparent p-0"
                                        >
                                            <Sends status={receives.status} kind="domain" />
                                        </button>
                                    )
                                ) : canManage && ready(domain.status) && !domain.imported ? (
                                    <Button variant="secondary" size="sm" onClick={setUp}>
                                        <Icon name="inbox" className="size-3.5" />
                                        Set up receiving
                                    </Button>
                                ) : (
                                    <span className="text-ink-muted">Not set up</span>
                                )}
                            </td>
                            <td onClick={(event) => event.stopPropagation()}>
                                {canManage && (
                                    <Menu
                                        label={`Actions for ${domain.name}`}
                                        items={[
                                            {
                                                label: 'View details',
                                                onSelect: () => router.visit(href, { preserveScroll: true }),
                                            },
                                            ...(ready(domain.status)
                                                ? [
                                                      {
                                                          label: `Add an address @${domain.name}`,
                                                          onSelect: () => actions.addAddressAt(domain.name),
                                                      },
                                                  ]
                                                : []),
                                            ...(actions.canAddRegion(domain.name)
                                                ? [
                                                      {
                                                          label: 'Send from another region',
                                                          onSelect: () => actions.addToRegion(domain.name, 'domain'),
                                                      },
                                                  ]
                                                : []),
                                            {
                                                label: 'Delete domain',
                                                onSelect: () =>
                                                    router.visit(`${href}?delete=1`, {
                                                        preserveScroll: true,
                                                    }),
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

function ReceiveEmail({ domain, receiving, onClose }: { domain: Row; receiving: Receiving; onClose: () => void }) {
    const { base } = useWorkspace();
    const check = () =>
        router.post(`${base}/identities/${receiving.id}/dns-checks`, {}, { preserveScroll: true, preserveState: true });

    return (
        <Drawer
            title={`Receive email for ${domain.name}`}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={check}>
                        Check now
                    </Button>
                    <Button onClick={onClose}>Done</Button>
                </>
            }
        >
            <p className="m-0">
                Sesame receives at <b>{receiving.name}</b>, a sub-domain only Sesame uses. Your normal email on{' '}
                {domain.name} keeps working.
            </p>

            <Step number={1} title="Add these records where you manage your domain">
                <p className="mt-0.5 mb-2.5 text-[13px] text-ink-muted">
                    Copy each one exactly. They only touch {receiving.name}.
                </p>
                <ReceivingRecords records={receiving.records} />
            </Step>

            <Step number={2} title="We check automatically">
                <p className="mt-0.5 mb-0 text-[13px] text-ink-muted">
                    Usually a few minutes, sometimes up to a day. You can close this; we’ll show it on this page.
                </p>
            </Step>

            <p className="m-0 rounded-[10px] bg-fill px-3.5 py-3 text-[13px]">
                Sesame adds one receiving rule in your AWS account. Your other rules stay as they are.
            </p>
            <p className="m-0 text-[13px]">
                After that,{' '}
                <Link href={`${base}/inboxes?add=1`} className="font-semibold text-ink">
                    create an inbox
                </Link>{' '}
                to pick which addresses land where.
            </p>
        </Drawer>
    );
}

function Step({ number, title, children }: { number: number; title: string; children: React.ReactNode }) {
    return (
        <div className="flex gap-2.5">
            <span className="grid size-6 flex-none place-items-center rounded-full bg-ink text-xs font-bold text-page">
                {number}
            </span>
            <div className="min-w-0 flex-1">
                <b className="block font-semibold">{title}</b>
                {children}
            </div>
        </div>
    );
}

function RegionPicker({
    regions,
    value,
    error,
    onChange,
}: {
    regions: Region[];
    value: string;
    error?: string;
    onChange: (region: string) => void;
}) {
    const [choosing, setChoosing] = useState(false);
    const region = regions.find((choice) => choice.region === value) ?? regions[0];

    return (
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
                        onClick={() => setChoosing(!choosing)}
                        className="ml-auto cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink"
                    >
                        {choosing ? 'Done' : 'Change'}
                    </button>
                )}
            </div>
            {choosing && (
                <div className="mt-2.5 flex flex-wrap gap-1.5">
                    {regions.map((choice) => (
                        <button
                            key={choice.region}
                            type="button"
                            aria-pressed={value === choice.region}
                            onClick={() => onChange(choice.region)}
                            className="min-h-9 cursor-pointer rounded-full border border-line bg-surface px-3 font-mono text-[12.5px] font-semibold text-ink aria-pressed:border-ink aria-pressed:bg-ink aria-pressed:text-page"
                        >
                            {choice.region}
                        </button>
                    ))}
                </div>
            )}
            {error && <span className="text-xs text-bad">{error}</span>}
        </div>
    );
}

function useSenderForm(regions: Region[], initial: string) {
    const { home_region } = useWorkspace();

    return useForm({
        name: initial,
        region: regions.some(({ region }) => region === home_region) ? home_region : regions[0].region,
    });
}

const inputClass =
    'h-11 rounded-lg border border-line bg-surface px-3 text-base outline-none focus:border-primary aria-invalid:border-bad sm:text-sm';

function AddDomain({ regions, initial, onClose }: { regions: Region[]; initial: string; onClose: () => void }) {
    const { base } = useWorkspace();
    const form = useSenderForm(regions, initial);
    const value = form.data.name.trim().toLowerCase();
    const valid = domainPattern.test(value);
    const submit = () => valid && form.post(`${base}/identities`);

    return (
        <Drawer
            title="Add a domain"
            onClose={onClose}
            footer={
                <>
                    <span className="text-[13px] text-ink-muted">
                        {valid ? `Opens ${value} with its DNS records` : 'Enter a domain to continue'}
                    </span>
                    <Button onClick={submit} disabled={!valid || form.processing}>
                        Add domain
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
                <p className="m-0 text-ink-muted">
                    Any address at the domain can send, signed with your DKIM. You’ll add a few DNS records on its page.
                </p>
                <label className="flex flex-col gap-1.5">
                    <span className="text-[13px] font-semibold">Domain</span>
                    <input
                        autoFocus
                        autoCapitalize="none"
                        spellCheck={false}
                        placeholder="acme.io"
                        value={form.data.name}
                        onChange={(event) => form.setData('name', event.target.value)}
                        aria-invalid={value !== '' && !valid}
                        className={inputClass}
                    />
                </label>
                {(form.errors.name || (value !== '' && !valid)) && (
                    <span className="-mt-1.5 text-[13px] font-semibold text-bad">
                        {form.errors.name ??
                            (value.includes('@')
                                ? 'That’s an address. Add it under Every address instead.'
                                : 'That’s not a domain. Add its ending, like acme.io.')}
                    </span>
                )}
                <RegionPicker
                    regions={regions}
                    value={form.data.region}
                    error={form.errors.region}
                    onChange={(region) => form.setData('region', region)}
                />
            </form>
        </Drawer>
    );
}

function AddAddress({
    regions,
    domains,
    initial,
    onClose,
}: {
    regions: Region[];
    domains: Row[];
    initial: string;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useSenderForm(regions, initial);
    const value = form.data.name.trim().toLowerCase();
    const match = value.match(addressPattern);
    const host = match?.[2] ?? '';
    const valid = match !== null && domainPattern.test(host);
    const domain = valid ? domains.find((candidate) => candidate.name === host) : undefined;
    const freeInbox = valid && !domain && freeInboxes.test(host) ? host : null;
    const suggestion = domains[0] && match && `${match[1]}@${domains[0].name}`;
    const submit = () => {
        if (!valid) {
            return;
        }
        if (domain && match) {
            router.post(
                `${base}/identities/${domain.id}/senders`,
                { local_part: match[1] },
                {
                    onSuccess: onClose,
                    onError: (errors) => form.setError('name', errors.local_part ?? ''),
                },
            );
            return;
        }
        form.post(`${base}/identities`);
    };

    return (
        <Drawer
            title="Add an address"
            onClose={onClose}
            footer={
                <>
                    <span className="text-[13px] text-ink-muted">
                        {!valid
                            ? 'Enter an email address to continue'
                            : domain
                              ? `Ready to send: ${domain.name} is verified`
                              : `Emails ${value} a link to confirm`}
                    </span>
                    <Button onClick={submit} disabled={!valid || form.processing}>
                        Add address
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
                <p className="m-0 text-ink-muted">
                    An address at one of your domains is ready at once. Any other address is confirmed with one click in
                    an email, with no DNS.
                </p>
                <label className="flex flex-col gap-1.5">
                    <span className="text-[13px] font-semibold">Email address</span>
                    <input
                        autoFocus
                        onFocus={(event) => initial.startsWith('@') && event.currentTarget.setSelectionRange(0, 0)}
                        inputMode="email"
                        autoCapitalize="none"
                        spellCheck={false}
                        placeholder={domains[0] ? `hello@${domains[0].name}` : 'hello@acme.io'}
                        value={form.data.name}
                        onChange={(event) => form.setData('name', event.target.value)}
                        aria-invalid={value !== '' && !valid}
                        className={inputClass}
                    />
                </label>
                {(form.errors.name || (value !== '' && !valid)) && (
                    <span className="-mt-1.5 text-[13px] font-semibold text-bad">
                        {form.errors.name ?? 'That’s not an email address, like billing@acme.io.'}
                    </span>
                )}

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
                        {suggestion && (
                            <button
                                type="button"
                                className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                                onClick={() => form.setData('name', suggestion)}
                            >
                                Use {suggestion}
                            </button>
                        )}
                    </div>
                )}

                {!domain && (
                    <RegionPicker
                        regions={regions}
                        value={form.data.region}
                        error={form.errors.region}
                        onChange={(region) => form.setData('region', region)}
                    />
                )}
            </form>
        </Drawer>
    );
}
