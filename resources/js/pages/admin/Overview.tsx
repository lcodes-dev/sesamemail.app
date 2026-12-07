import { Link } from '@inertiajs/react';

import Card from '@/components/Card';
import { Counted, type Need, NeedRow } from '@/components/Needs';
import PageHeader from '@/components/PageHeader';
import ProgressBar from '@/components/ProgressBar';
import { Limit, Stat, type Stats, countChange, percent, rate, rateChange, ratios } from '@/components/Stats';
import AdminLayout from '@/layouts/AdminLayout';
import { day, number } from '@/lib/format';
import { type RegionHealth, backingUp } from '@/lib/ingest';
import type { TenantTraffic } from '@/types';

interface Props {
    account: string | null;
    stats: Stats;
    tenants: TenantTraffic[];
    limit_requests: { workspace: string; requested_quota: number; created_at: string }[];
    ingest: RegionHealth[];
    events_last_hour: number;
}

const complaintLimit = 0.001;

export default function Overview({ account, stats, tenants, limit_requests, ingest, events_last_hour }: Props) {
    const needs = needsOf({ tenants, limit_requests, ingest });
    const busiest = tenants.filter((tenant) => tenant.sent > 0).slice(0, 5);

    return (
        <AdminLayout title="Overview">
            <PageHeader
                title="Overview"
                description={[
                    needs.length
                        ? `${needs.length} thing${needs.length > 1 ? 's need' : ' needs'} you`
                        : 'Nothing needs you',
                    `${tenants.length} tenant${tenants.length === 1 ? '' : 's'}`,
                    account && `AWS account ${account}`,
                ]
                    .filter(Boolean)
                    .join(' · ')}
            />

            <div className="mb-3 grid gap-2 sm:grid-cols-3">
                <Stat
                    label="Sent"
                    value={number(stats.sent.total)}
                    change={countChange(stats.sent)}
                    series={stats.sent.hourly}
                    note={stats.sent.before ? `${number(stats.sent.before)} the day before` : undefined}
                />
                <Stat
                    label="Bounce rate"
                    value={percent(stats.bounced.total, stats.sent.total)}
                    change={rateChange(stats.bounced, stats.sent, true)}
                    series={ratios(stats.bounced, stats.sent)}
                >
                    <Limit rate={rate(stats.bounced.total, stats.sent.total)} limit={0.05} label="5%" />
                </Stat>
                <Stat
                    label="Complaint rate"
                    value={percent(stats.complained.total, stats.sent.total, 3)}
                    change={rateChange(stats.complained, stats.sent, true)}
                    series={ratios(stats.complained, stats.sent)}
                >
                    <Limit rate={rate(stats.complained.total, stats.sent.total)} limit={complaintLimit} label="0.1%" />
                </Stat>
            </div>

            <div className="grid items-start gap-3 xl:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
                <Card
                    title="Sending most"
                    description="Last 24 hours"
                    actions={
                        <Link href="/admin/tenants" className="text-[13px] font-semibold no-underline">
                            All tenants
                        </Link>
                    }
                    flush
                >
                    {busiest.length > 0 ? (
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Tenant</th>
                                    <th className="max-md:hidden">Region</th>
                                    <th className="text-right!">Sent</th>
                                    <th className="max-sm:hidden">Of daily quota</th>
                                    <th className="text-right! max-sm:hidden">Bounce</th>
                                    <th className="text-right!">Complaint</th>
                                </tr>
                            </thead>
                            <tbody>
                                {busiest.map((tenant) => (
                                    <TenantRow key={tenant.slug} tenant={tenant} />
                                ))}
                            </tbody>
                        </table>
                    ) : (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">No tenant sent anything in the last 24 hours.</p>
                    )}
                </Card>

                <Card title={<Counted count={needs.length}>Needs you</Counted>} flush>
                    {needs.map((need) => (
                        <NeedRow key={need.title} need={need} />
                    ))}
                    {ingestHealthy(ingest) && (
                        <NeedRow
                            need={{
                                tone: 'ok',
                                title: 'Event ingest healthy',
                                detail: `${number(events_last_hour)} events in the last hour, no backlog.`,
                            }}
                        />
                    )}
                </Card>
            </div>
        </AdminLayout>
    );
}

function TenantRow({ tenant }: { tenant: TenantTraffic }) {
    const share = tenant.daily_quota ? Math.min(100, Math.round((tenant.sent / tenant.daily_quota) * 100)) : null;

    return (
        <tr>
            <td>
                <Link href={`/admin/tenants/${tenant.slug}`} className="font-semibold">
                    {tenant.name}
                </Link>
            </td>
            <td className="font-mono text-[12.5px] max-md:hidden">{tenant.home_region}</td>
            <td className="text-right tabular-nums">{number(tenant.sent)}</td>
            <td className="max-sm:hidden">
                {share === null ? (
                    '—'
                ) : (
                    <div className="flex items-center gap-2">
                        <div className="w-24">
                            <ProgressBar percent={share} />
                        </div>
                        <span className="text-xs text-ink-muted tabular-nums">{share}%</span>
                    </div>
                )}
            </td>
            <td className="text-right tabular-nums max-sm:hidden">{percent(tenant.bounced, tenant.sent, 2)}</td>
            <td className={`text-right tabular-nums ${overComplaints(tenant) ? 'text-bad' : ''}`}>
                {percent(tenant.complained, tenant.sent, 3)}
            </td>
        </tr>
    );
}

function ingestHealthy(ingest: RegionHealth[]) {
    return ingest.every((region) => region.readable && !region.dead_letters && !backingUp(region));
}

function overComplaints(tenant: TenantTraffic) {
    return tenant.sent > 0 && rate(tenant.complained, tenant.sent) >= complaintLimit;
}

function needsOf({ tenants, limit_requests, ingest }: Pick<Props, 'tenants' | 'limit_requests' | 'ingest'>): Need[] {
    const needs: Need[] = tenants.filter(overComplaints).map((tenant) => ({
        tone: 'bad',
        title: `${tenant.name} is over its complaint threshold`,
        detail: `${percent(tenant.complained, tenant.sent, 3)} complaints in 24 h, above the 0.1% limit. ${number(tenant.complained)} of ${number(tenant.sent)} sends.`,
        action: { label: `Review ${tenant.name}`, href: `/admin/tenants/${tenant.slug}` },
    }));

    if (limit_requests.length > 0) {
        const asks = limit_requests
            .slice(0, 2)
            .map((request) => `${request.workspace} asks for ${number(request.requested_quota)} a day`);
        needs.push({
            tone: 'warn',
            title: `${limit_requests.length} limit request${limit_requests.length > 1 ? 's' : ''} waiting`,
            detail: `${asks.join(', ')}. Oldest ${day(limit_requests[0].created_at)}.`,
            action: { label: 'Review requests', href: '/admin/limit-requests' },
        });
    }

    const waiting = ingest.reduce((total, region) => total + (region.waiting ?? 0), 0);
    const dead = ingest.reduce((total, region) => total + (region.dead_letters ?? 0), 0);
    if (!ingestHealthy(ingest)) {
        needs.push({
            tone: 'bad',
            title: 'Event ingest needs a look',
            detail: `${number(waiting)} events waiting, ${number(dead)} dead letters.`,
            action: { label: 'Open settings', href: '/admin/settings' },
        });
    }

    return needs;
}
