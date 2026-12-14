import { Link, router } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import Menu from '@/components/ui/Menu';
import Pill from '@/components/ui/Pill';
import { number, regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Identity, ReceivingDomain } from '@/types';

export type IdentityRow = Identity & { senders_count: number };

export interface AddressRow {
    address: string;
    identity_id: string;
    kind: Identity['kind'];
    region: string;
    status: Identity['status'];
    imported: boolean;
    sent: number | null;
    inbox: { id: string; name: string; forwards_to: string | null } | null;
}

export interface SenderActions {
    addAddressAt: (domain: string) => void;
    addToRegion: (name: string, kind: 'domain' | 'address') => void;
    canAddRegion: (name: string) => boolean;
}

export const identityReady = (status: Identity['status']) => status === 'verified';

function RegionCell({ region }: { region: string }) {
    return (
        <span className="flex flex-col">
            <span className="truncate">{regionName(region)}</span>
            <code className="font-mono text-xs text-ink-muted">{region}</code>
        </span>
    );
}

function Sends({ status, kind }: { status: Identity['status']; kind: Identity['kind'] }) {
    if (identityReady(status)) {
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

export function AddressesTable({
    addresses,
    canManage,
    actions,
}: {
    addresses: AddressRow[];
    canManage: boolean;
    actions: SenderActions;
}) {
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
                            key={`${address.identity_id}-${address.address}`}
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

export function DomainsTable({
    domains,
    receiving,
    sent,
    canManage,
    onReceiving,
    actions,
}: {
    domains: IdentityRow[];
    receiving: Record<string, ReceivingDomain>;
    sent: Record<string, number>;
    canManage: boolean;
    onReceiving: (id: string) => void;
    actions: SenderActions;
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
                                    identityReady(receives.status) ? (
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
                                ) : canManage && identityReady(domain.status) && !domain.imported ? (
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
                                            ...(identityReady(domain.status)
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
