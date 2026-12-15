import { Link } from '@inertiajs/react';

import Card from '@/components/ui/Card';
import { Counted, type Need, NeedRow } from '@/components/Needs';
import PageHeader from '@/components/ui/PageHeader';
import { Limit, Stat, type Stats, countChange, percent, rate, rateChange, ratios } from '@/components/Stats';
import AdminLayout from '@/layouts/AdminLayout';
import { number } from '@/lib/format';
import { type RegionHealth, backingUp } from '@/lib/ingest';
import type { WorkspaceTraffic } from '@/types';

interface Props {
    stats: Stats;
    workspaces: WorkspaceTraffic[];
    ingest: RegionHealth[];
    events_last_hour: number;
}

const complaintLimit = 0.001;

export default function Overview({ stats, workspaces, ingest, events_last_hour }: Props) {
    const needs = needsOf({ workspaces, ingest });
    const busiest = workspaces.filter((workspace) => workspace.sent > 0).slice(0, 5);

    return (
        <AdminLayout title="Overview">
            <PageHeader
                title="Overview"
                description={[
                    needs.length
                        ? `${needs.length} thing${needs.length > 1 ? 's need' : ' needs'} you`
                        : 'Nothing needs you',
                    `${workspaces.length} workspace${workspaces.length === 1 ? '' : 's'}`,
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
                <Card title="Sending most" description="Last 24 hours" flush>
                    {busiest.length > 0 ? (
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Workspace</th>
                                    <th className="max-md:hidden">Region</th>
                                    <th className="text-right!">Sent</th>
                                    <th className="text-right! max-sm:hidden">Bounce</th>
                                    <th className="text-right!">Complaint</th>
                                </tr>
                            </thead>
                            <tbody>
                                {busiest.map((workspace) => (
                                    <WorkspaceRow key={workspace.slug} workspace={workspace} />
                                ))}
                            </tbody>
                        </table>
                    ) : (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing was sent in the last 24 hours.</p>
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

function WorkspaceRow({ workspace }: { workspace: WorkspaceTraffic }) {
    return (
        <tr>
            <td>
                <Link href={`/w/${workspace.slug}/overview`} className="font-semibold">
                    {workspace.name}
                </Link>
            </td>
            <td className="font-mono text-ui max-md:hidden">{workspace.home_region}</td>
            <td className="text-right tabular-nums">{number(workspace.sent)}</td>
            <td className="text-right tabular-nums max-sm:hidden">{percent(workspace.bounced, workspace.sent, 2)}</td>
            <td className={`text-right tabular-nums ${overComplaints(workspace) ? 'text-bad' : ''}`}>
                {percent(workspace.complained, workspace.sent, 3)}
            </td>
        </tr>
    );
}

function ingestHealthy(ingest: RegionHealth[]) {
    return ingest.every((region) => region.readable && !region.dead_letters && !backingUp(region));
}

function overComplaints(workspace: WorkspaceTraffic) {
    return workspace.sent > 0 && rate(workspace.complained, workspace.sent) >= complaintLimit;
}

function needsOf({ workspaces, ingest }: Pick<Props, 'workspaces' | 'ingest'>): Need[] {
    const needs: Need[] = workspaces.filter(overComplaints).map((workspace) => ({
        tone: 'bad',
        title: `${workspace.name} is over its complaint threshold`,
        detail: `${percent(workspace.complained, workspace.sent, 3)} complaints in 24 h, above the 0.1% limit. ${number(workspace.complained)} of ${number(workspace.sent)} sends.`,
    }));

    const waiting = ingest.reduce((total, region) => total + (region.waiting ?? 0), 0);
    const dead = ingest.reduce((total, region) => total + (region.dead_letters ?? 0), 0);
    if (!ingestHealthy(ingest)) {
        needs.push({
            tone: 'bad',
            title: 'Event ingest needs a look',
            detail: `${number(waiting)} events waiting, ${number(dead)} dead letters.`,
            action: { label: 'Open event ingest', href: '/admin/ingest' },
        });
    }

    return needs;
}
