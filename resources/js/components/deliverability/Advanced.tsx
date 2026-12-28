import { router } from '@inertiajs/react';
import { useState } from 'react';

import TrackingDomain, { type TrackingSettings } from '@/components/deliverability/TrackingDomain';
import { percent } from '@/components/Stats';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Dialog from '@/components/ui/Dialog';
import SettingRow from '@/components/ui/SettingRow';
import Switch from '@/components/ui/Switch';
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
    children,
}: {
    regions: RegionSettings[];
    /** Whether this person may change what happens in AWS, once Sesame has the permissions. */
    canManage: boolean;
    postmaster: PostmasterStatus | null;
    postmasterEnabled: boolean;
    children?: React.ReactNode;
}) {
    const { base } = useWorkspace();
    const [moving, setMoving] = useState<RegionSettings | null>(null);
    const change = (region: RegionSettings, values: { every_region?: boolean; checks_addresses?: boolean }) =>
        router.put(`${base}/deliverability/regions/${region.id}`, values, { preserveScroll: true });
    const named = (name: string, region: RegionSettings) =>
        regions.length > 1 ? `${name} · ${regionName(region.region)}` : name;

    return (
        <Card title="Advanced" flush>
            {postmasterEnabled && <Postmaster status={postmaster} canManage={canManage} />}
            {children}
            {regions.map((region) => (
                <div key={region.id} className="border-b border-divider last:border-b-0">
                    <SettingRow
                        label={named('Address checks', region)}
                        value={region.checks_addresses ? 'On' : 'Off'}
                        info={
                            <span>
                                Amazon checks each campaign address and skips the ones that would probably bounce. It
                                costs $0.01 for 1,000 addresses, on your AWS bill.
                            </span>
                        }
                        action={
                            canManage && (
                                <Switch
                                    label="Address checks"
                                    checked={region.checks_addresses}
                                    onChange={(checks_addresses) => change(region, { checks_addresses })}
                                />
                            )
                        }
                    />
                    <SettingRow
                        label={named('Dedicated IPs', region)}
                        value={
                            region.dedicated
                                ? `On${region.ips.length > 0 ? ` · ${region.ips.length}` : ', starting'}`
                                : region.suggested
                                  ? 'Off, could help'
                                  : 'Off'
                        }
                        info={
                            <span>
                                Your campaigns go out from IPs nobody else uses, which Amazon warms up over some weeks.
                                They help steady, large senders. They don’t mend a bad reputation, and getting one off a
                                block list is up to you.
                            </span>
                        }
                    >
                        {region.dedicated ? (
                            <>
                                <span className="text-ui">
                                    {region.from_dedicated
                                        ? `${region.from_dedicated}% of campaign mail left from them in the last 7 days.`
                                        : 'Amazon is still setting them up. Mail uses shared IPs meanwhile.'}{' '}
                                    <span className="font-mono text-xs break-words text-ink-muted">
                                        {region.ips.join(', ')}
                                    </span>
                                </span>
                                {canManage && (
                                    <span>
                                        <Button
                                            variant="secondary"
                                            onClick={() =>
                                                router.delete(
                                                    `${base}/deliverability/regions/${region.id}/dedicated-ips`,
                                                    { preserveScroll: true },
                                                )
                                            }
                                        >
                                            Back to shared IPs
                                        </Button>
                                    </span>
                                )}
                            </>
                        ) : (
                            <>
                                <span className="text-ui">
                                    {region.suggested
                                        ? 'You send 3,000+ emails on most days.'
                                        : 'You send less than 3,000 emails on most days. Shared IPs usually do better then.'}
                                </span>
                                {canManage && (
                                    <span>
                                        <Button variant="secondary" onClick={() => setMoving(region)}>
                                            Use dedicated IPs
                                        </Button>
                                    </span>
                                )}
                            </>
                        )}
                    </SettingRow>
                    {region.dedicated && <BlockLists region={region} label={named('Block lists', region)} />}
                    {region.tracking && (
                        <TrackingDomain
                            label={named('Link domain', region)}
                            path={`${base}/deliverability/regions/${region.id}/tracking-domain`}
                            settings={region.tracking}
                            canManage={canManage}
                        />
                    )}
                    {!region.dedicated && (
                        <SettingRow
                            label={named('Shared IPs', region)}
                            value={region.every_region ? 'Every AWS region' : 'This region'}
                            info={
                                <span>
                                    Amazon can also send campaigns from its shared IPs in other regions. It’s free, and
                                    may help while a provider blocks the ones here.
                                </span>
                            }
                            action={
                                canManage && (
                                    <Switch
                                        label="Shared IPs of every region"
                                        checked={region.every_region}
                                        onChange={(every_region) => change(region, { every_region })}
                                    />
                                )
                            }
                        />
                    )}
                </div>
            ))}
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
        <span>
            Gmail shares how many people mark your mail as spam only there. Sesame reads it once a day and warns you
            near the 0.1% Gmail allows.
        </span>
    );

    if (!status || status.connection.last_error) {
        return (
            <SettingRow
                label="Google Postmaster"
                value={status ? 'Google ended the connection' : 'Not connected'}
                problem={status !== null}
                info={info}
                action={connect}
            />
        );
    }

    return (
        <SettingRow
            label="Google Postmaster"
            value={status.connection.pulled_at ? `Read ${ago(status.connection.pulled_at)}` : 'Connected'}
            info={info}
        >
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
