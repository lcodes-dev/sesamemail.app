import { router } from '@inertiajs/react';
import { useState } from 'react';

import TrackingDomain, { type TrackingSettings } from '@/components/deliverability/TrackingDomain';
import { percent } from '@/components/Stats';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Dialog from '@/components/ui/Dialog';
import Info from '@/components/ui/Info';
import SettingRow from '@/components/ui/SettingRow';
import Switch from '@/components/ui/Switch';
import Tabs from '@/components/ui/Tabs';
import { ago, number, regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

export interface RegionSettings {
    id: string;
    region: string;
    dedicated: boolean;
    ips: string[];
    suggested: boolean;
    emails: number;
    cost: number;
    from_dedicated: number | null;
    every_region: boolean;
    checks_addresses: boolean;
    /** The block lists its IPs or domains are on, checked daily while it has dedicated IPs. */
    listings: { name: string; list: string; url: string }[];
    listings_checked_at: string | null;
    tracking: TrackingSettings | null;
}

export interface PostmasterStatus {
    connection: { last_error: string | null; pulled_at: string | null };
    domains: { domain: string; found: boolean; verdict: string | null; reason: string | null }[];
    days: { domain: string; day: string; spam_rate: number | null }[];
}

export default function Advanced({
    regions,
    canManage,
    postmaster,
    postmasterEnabled,
    open,
    onToggle,
    children,
}: {
    regions: RegionSettings[];
    /** Whether this person may change what happens in AWS, once Sesame has the permissions. */
    canManage: boolean;
    postmaster: PostmasterStatus | null;
    postmasterEnabled: boolean;
    open: boolean;
    onToggle: (open: boolean) => void;
    children?: React.ReactNode;
}) {
    const { base } = useWorkspace();
    const [moving, setMoving] = useState<RegionSettings | null>(null);
    const [shown, setShown] = useState(regions[0]?.id);
    const region = regions.find(({ id }) => id === shown) ?? regions[0];
    const dedicated = regions.some((region) => region.dedicated);
    const names = Object.fromEntries(regions.map(({ id, region }) => [id, regionName(region)]));

    return (
        <Card flush>
            <SettingRow
                group
                label="Advanced"
                value={
                    regions.length > 0
                        ? `${dedicated ? 'Dedicated' : 'Shared'} IPs, ${regions.length} ${regions.length === 1 ? 'region' : 'regions'}`
                        : ''
                }
                open={open}
                onToggle={onToggle}
            >
                {postmasterEnabled && <Postmaster status={postmaster} canManage={canManage} />}
                {children}
                {region && (
                    <div className="p-3.5">
                        <div className="overflow-hidden rounded-control border border-line bg-subtle">
                            <div className="flex flex-wrap items-center gap-3 border-b border-divider px-3.5 py-2.5">
                                <b className="flex-1 text-ui font-semibold">Settings for {regionName(region.region)}</b>
                                {regions.length > 1 &&
                                    (regions.length > 3 ? (
                                        <select
                                            aria-label="Region"
                                            value={region.id}
                                            onChange={(event) => setShown(event.target.value)}
                                            className="h-8 cursor-pointer rounded-control border border-line bg-surface px-2 text-ui font-semibold"
                                        >
                                            {regions.map(({ id }) => (
                                                <option key={id} value={id}>
                                                    {names[id]}
                                                </option>
                                            ))}
                                        </select>
                                    ) : (
                                        <Tabs options={names} value={region.id} onChange={setShown} />
                                    ))}
                            </div>
                            <SettingRow
                                key={`checks-${region.id}`}
                                label="Address checks"
                                value={region.checks_addresses ? 'On' : 'Off'}
                                info={
                                    <span>
                                        Checks that an address is real before a campaign goes to it. Amazon charges
                                        $0.01 for 1,000 addresses, on your AWS bill.
                                    </span>
                                }
                                action={
                                    canManage && (
                                        <Switch
                                            label="Address checks"
                                            checked={region.checks_addresses}
                                            onChange={(checks_addresses) =>
                                                router.put(
                                                    `${base}/deliverability/regions/${region.id}`,
                                                    { checks_addresses },
                                                    { preserveScroll: true },
                                                )
                                            }
                                        />
                                    )
                                }
                            />
                            <SendingIPs
                                key={`ips-${region.id}`}
                                region={region}
                                canManage={canManage}
                                onDedicated={() => setMoving(region)}
                            />
                            {region.dedicated && <BlockLists region={region} label="Block lists" />}
                            {region.tracking && (
                                <TrackingDomain
                                    key={`links-${region.id}`}
                                    label="Link domain"
                                    path={`${base}/deliverability/regions/${region.id}/tracking-domain`}
                                    settings={region.tracking}
                                    canManage={canManage}
                                />
                            )}
                        </div>
                    </div>
                )}
            </SettingRow>
            {moving && (
                <Dialog
                    title="Use dedicated IPs?"
                    lead={`$15 a month plus $0.08 for 1,000 emails, on your AWS bill. Your last 30 days had ${number(moving.emails)} campaign emails, so about $${moving.cost.toFixed(0)} a month. It’s included in the SES Pro plan.`}
                    onClose={() => setMoving(null)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setMoving(null)}>
                                Not now
                            </Button>
                            <Button
                                onClick={() => {
                                    router.post(
                                        `${base}/deliverability/regions/${moving.id}/dedicated-ips`,
                                        {},
                                        { preserveScroll: true },
                                    );
                                    setMoving(null);
                                }}
                            >
                                Use them
                            </Button>
                        </>
                    }
                >
                    <p className="m-0 text-ui text-ink-muted">
                        Only campaigns move. Account email stays on shared IPs. If a provider blocks your IP, asking it
                        to stop is up to you.
                    </p>
                </Dialog>
            )}
        </Card>
    );
}

type IPs = 'shared' | 'every' | 'dedicated';

function SendingIPs({
    region,
    canManage,
    onDedicated,
}: {
    region: RegionSettings;
    canManage: boolean;
    onDedicated: () => void;
}) {
    const { base } = useWorkspace();
    const path = `${base}/deliverability/regions/${region.id}`;
    const now: IPs = region.dedicated ? 'dedicated' : region.every_region ? 'every' : 'shared';
    const pick = (next: IPs) => {
        if (next === 'dedicated') {
            onDedicated();
            return;
        }
        const share = () =>
            region.every_region !== (next === 'every') &&
            router.put(path, { every_region: next === 'every' }, { preserveScroll: true });
        if (region.dedicated) {
            router.delete(`${path}/dedicated-ips`, { preserveScroll: true, onSuccess: () => void share() });
        } else {
            share();
        }
    };
    const choices: { value: IPs; name: string; price: string; about: string }[] = [
        {
            value: 'shared',
            name: 'Shared',
            price: 'Free',
            about: 'Amazon looks after these IPs. Other senders use them too.',
        },
        {
            value: 'every',
            name: 'Shared in every region',
            price: 'Free',
            about: 'Amazon may send from its shared IPs in other regions too, outside the EU as well. It can help while a provider blocks the ones here.',
        },
        {
            value: 'dedicated',
            name: 'Dedicated',
            price: `$15 a month, for 3,000+ emails on most days${region.suggested ? '. You send that much' : ''}`,
            about: 'Only you use these IPs, so other senders can’t hurt your reputation. Amazon warms them up over some weeks.',
        },
    ];

    return (
        <SettingRow
            label="Sending IPs"
            value={choices.find(({ value }) => value === now)?.name}
            info={<span>The servers your campaigns leave from. Inboxes trust some more than others.</span>}
        >
            <div role="radiogroup" aria-label="Sending IPs" className="flex flex-col">
                {choices.map((choice) => (
                    <div key={choice.value} className="flex min-h-9 items-center gap-2 text-ui">
                        <label className="flex cursor-pointer items-center gap-2.5 has-disabled:cursor-default">
                            <input
                                type="radio"
                                name={`ips-${region.id}`}
                                className="accent-primary"
                                disabled={!canManage}
                                checked={choice.value === now}
                                onChange={() => pick(choice.value)}
                            />
                            {choice.name}
                        </label>
                        <Info label={choice.name}>
                            <span>{choice.about}</span>
                        </Info>
                        <span className="min-w-0 flex-1 text-right text-ink-muted">{choice.price}</span>
                    </div>
                ))}
            </div>
            {region.dedicated && (
                <span className="text-ui text-ink-muted">
                    {region.from_dedicated
                        ? `${region.from_dedicated}% of campaign email left from them in the last 7 days.`
                        : 'Amazon is still setting them up. Your email uses shared IPs meanwhile.'}{' '}
                    <span className="font-mono text-xs wrap-break-word">{region.ips.join(', ')}</span>
                </span>
            )}
        </SettingRow>
    );
}

function BlockLists({ region, label }: { region: RegionSettings; label: string }) {
    const listed = region.listings.length > 0;

    return (
        <SettingRow
            label={label}
            value={
                listed
                    ? `On ${region.listings.length} ${region.listings.length === 1 ? 'list' : 'lists'}`
                    : region.listings_checked_at
                      ? `On none, checked ${ago(region.listings_checked_at)}`
                      : 'First check within a day'
            }
            problem={listed}
            info={
                <span>
                    Providers look up your IPs and domains in these lists of spam senders. Sesame checks them once a
                    day.
                </span>
            }
        >
            {listed &&
                region.listings.map((listing) => (
                    <span key={listing.name + listing.list} className="flex items-center gap-3 text-ui">
                        <b className="min-w-0 flex-1 truncate font-semibold">{listing.name}</b>
                        <a href={listing.url} target="_blank" rel="noreferrer">
                            Ask {listing.list} to remove it ↗
                        </a>
                    </span>
                ))}
        </SettingRow>
    );
}

function Postmaster({ status, canManage }: { status: PostmasterStatus | null; canManage: boolean }) {
    const { base } = useWorkspace();
    const path = `${base}/deliverability/postmaster`;
    const connect = canManage && (
        <Button variant="secondary" size="sm" onClick={() => router.post(path)}>
            {status ? 'Connect again' : 'Connect'}
        </Button>
    );
    const info = (
        <span>How often people on Gmail mark your email as spam, from Google Postmaster. Keep it under 0.1%.</span>
    );

    if (!status || status.connection.last_error) {
        return (
            <SettingRow
                label="Gmail spam reports"
                value={status ? 'Google ended the connection' : 'Not connected'}
                problem={status !== null}
                info={info}
                action={connect}
            />
        );
    }

    return (
        <SettingRow label="Gmail spam reports" value={'Connected'} info={info}>
            {status.domains.map((domain) => {
                const last = status.days.filter((day) => day.domain === domain.domain && day.spam_rate !== null).at(-1);

                return (
                    <span key={domain.domain} className="flex items-center gap-3 text-ui">
                        <b className="min-w-0 flex-1 truncate font-semibold">{domain.domain}</b>
                        {domain.found ? (
                            <span className={(last?.spam_rate ?? 0) >= 0.001 ? 'text-bad' : 'text-ink-muted'}>
                                {last
                                    ? `${percent(last.spam_rate ?? 0, 1, 2)} marked as spam`
                                    : 'Too little mail for numbers'}
                            </span>
                        ) : (
                            <a href="https://postmaster.google.com/managedomains" target="_blank" rel="noreferrer">
                                Not in this Google account, add it ↗
                            </a>
                        )}
                    </span>
                );
            })}
            {canManage && (
                <span>
                    <Button variant="secondary" onClick={() => router.delete(path, { preserveScroll: true })}>
                        Disconnect
                    </Button>
                </span>
            )}
        </SettingRow>
    );
}
