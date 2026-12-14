import { useState } from 'react';

import { type Need, NeedRow } from '@/components/Needs';
import EnableRegion from '@/components/aws/EnableRegion';
import { AddAddress, AddDomain, type SenderRegion, domainPattern } from '@/components/identities/AddSenderDrawers';
import IdentityDrawer, { type Selected } from '@/components/identities/IdentityDrawer';
import ReceiveEmailDrawer from '@/components/identities/ReceiveEmailDrawer';
import {
    type AddressRow,
    AddressesTable,
    DomainsTable,
    type IdentityRow,
    type SenderActions,
    identityReady,
} from '@/components/identities/SenderTables';
import Button from '@/components/ui/Button';
import { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Icon from '@/components/ui/Icon';
import PageHeader from '@/components/ui/PageHeader';
import { Counted } from '@/components/ui/primitives';
import AppLayout from '@/layouts/AppLayout';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { ReceivingDomain } from '@/types';

interface Props {
    identities: IdentityRow[];
    addresses: AddressRow[];
    receiving: Record<string, ReceivingDomain>;
    sent: Record<string, number>;
    regions: SenderRegion[];
    available: string[];
    account: string | null;
    can_manage: boolean;
    can_manage_aws: boolean;
    selected?: Selected;
}

/** What's being added: a domain or an address, maybe prefilled, maybe in a region it isn't in yet. */
type Adding = { kind: 'domain' | 'address'; initial: string; regions?: SenderRegion[] } | null;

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
    const query = useQuery();
    const requested = query.get('add');
    const canAdd = can_manage && regions.length > 0;
    const [adding, setAdding] = useState<Adding>(
        !canAdd || requested === null
            ? null
            : requested === 'address'
              ? { kind: 'address', initial: '' }
              : { kind: 'domain', initial: domainPattern.test(requested) ? requested : '' },
    );
    const [enabling, setEnabling] = useState(query.get('region') !== null && can_manage_aws);
    const otherRegions = (name: string) =>
        regions.filter(
            ({ region }) => !identities.some((identity) => identity.name === name && identity.region === region),
        );
    const actions: SenderActions = {
        addAddressAt: (domain) => setAdding({ kind: 'address', initial: `@${domain}` }),
        addToRegion: (name, kind) => setAdding({ kind, initial: name, regions: otherRegions(name) }),
        canAddRegion: (name) => canAdd && otherRegions(name).length > 0,
    };
    const [receivingFor, setReceivingFor] = useState<string | null>(null);
    const domains = identities.filter((identity) => identity.kind === 'domain');
    const verifiedDomains = domains.filter((domain) => identityReady(domain.status));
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
                            <AddButton onClick={() => setEnabling(true)}>Enable a region</AddButton>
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
                    <AddressesTable addresses={addresses} canManage={can_manage} actions={actions} />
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
                    <DomainsTable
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
                <ReceiveEmailDrawer
                    domain={shown}
                    receiving={receiving[shown.id]}
                    onClose={() => setReceivingFor(null)}
                />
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
    identities: IdentityRow[];
    domains: IdentityRow[];
    receiving: Props['receiving'];
    onReceiving: (id: string) => void;
}) {
    const { base } = useWorkspace();
    const waiting = identities.filter((identity) => !identityReady(identity.status) && !identity.imported);
    const receivingWaiting = domains.filter(
        (domain) => receiving[domain.id] && !identityReady(receiving[domain.id].status),
    );
    const items: { key: string; need: Need }[] = [
        ...waiting.map((identity) => {
            const href = `${base}/identities/${identity.id}`;
            const isDomain = identity.kind === 'domain';

            return {
                key: identity.id,
                need: {
                    tone: (identity.status === 'failed' ? 'bad' : 'warn') as Need['tone'],
                    title: identity.name,
                    detail:
                        identity.status === 'failed'
                            ? 'Couldn’t be verified. Check its records and try again.'
                            : isDomain
                              ? 'Can’t send yet. Add its DNS records to finish.'
                              : 'Waiting for someone to click the link we emailed.',
                    action: isDomain
                        ? { label: 'View DNS records', href }
                        : { label: 'Resend email', href: `${href}/resends`, method: 'post' as const },
                },
            };
        }),
        ...receivingWaiting.map((domain) => ({
            key: receiving[domain.id].id,
            need: {
                tone: 'warn' as const,
                title: domain.name,
                detail: 'Can’t receive email yet. Add its receiving records to finish.',
                action: { label: 'View DNS records', onClick: () => onReceiving(domain.id) },
            },
        })),
    ];

    if (items.length === 0) {
        return null;
    }

    return (
        <Card
            title={
                <Counted count={items.length} tone="solid">
                    Needs you
                </Counted>
            }
            flush
        >
            {items.map(({ key, need }) => (
                <NeedRow key={key} need={need} buttons />
            ))}
        </Card>
    );
}
