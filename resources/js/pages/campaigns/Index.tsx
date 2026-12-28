import { Link } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import NewCampaignDrawer, { type CampaignAudience } from '@/components/marketing/NewCampaignDrawer';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import ProgressBar from '@/components/ui/ProgressBar';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';
import { label } from '@/lib/labels';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { ApprovedEmail, CampaignStatus, FilterOptions, LinkTags, Segment, SenderOption, Paces } from '@/types';

interface Row {
    id: string;
    name: string;
    status: CampaignStatus;
    total: number;
    sent: number;
    failed: number;
    /** Another app sends the campaign when these are null. */
    list: string | null;
    template: string | null;
    number: number | null;
    scheduled_at: string | null;
}

interface Props {
    campaigns: Row[];
    lists: CampaignAudience[];
    senders: SenderOption[];
    emails: ApprovedEmail[];
    inboxes: { id: string; name: string }[];
    reply_inbox_id: string | null;
    link_tags: LinkTags;
    segments: Segment[];
    filter_options: FilterOptions;
    paces: Paces;
}

export default function Index({
    campaigns,
    lists,
    senders,
    emails,
    inboxes,
    reply_inbox_id,
    link_tags,
    segments,
    filter_options,
    paces,
}: Props) {
    const { base } = useWorkspace();
    const [creating, setCreating] = useState(useQuery().has('new'));

    return (
        <AppLayout title="Campaigns">
            <PageHeader
                title="Campaigns"
                description="Paced sends to your lists. Only approved templates can be used."
                actions={<Button onClick={() => setCreating(true)}>New campaign</Button>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Campaign</th>
                            <th>Status</th>
                            <th className="w-[22%]">Progress</th>
                            <th className="max-sm:hidden">Audience</th>
                            <th className="max-md:hidden">Template</th>
                        </tr>
                    </thead>
                    <tbody>
                        {campaigns.map((campaign) => {
                            const done = campaign.sent + campaign.failed;

                            return (
                                <tr key={campaign.id}>
                                    <td>
                                        <Link
                                            href={`${base}/campaigns/${campaign.id}`}
                                            className="font-semibold text-ink"
                                        >
                                            {campaign.name}
                                        </Link>
                                    </td>
                                    <td>
                                        <Pill status={campaign.status}>{label(campaign.status)}</Pill>
                                        {campaign.status === 'scheduled' && campaign.scheduled_at && (
                                            <span className="block text-xs text-ink-muted">
                                                {dateTime(campaign.scheduled_at)}
                                            </span>
                                        )}
                                    </td>
                                    <td>
                                        {campaign.total > 0 && (
                                            <ProgressBar
                                                percent={(done / campaign.total) * 100}
                                                striped={campaign.status === 'sending'}
                                            />
                                        )}
                                        <span className="mt-1 block text-xs text-ink-muted tabular-nums">
                                            {number(done)} of {number(campaign.total)}
                                            {campaign.failed > 0 && (
                                                <span className="text-bad"> · {number(campaign.failed)} failed</span>
                                            )}
                                        </span>
                                    </td>
                                    <td className="max-sm:hidden">{campaign.list ?? 'API'}</td>
                                    <td className="text-ink-muted max-md:hidden">
                                        {campaign.template
                                            ? `${campaign.template} v${campaign.number}`
                                            : 'Sent by your app'}
                                    </td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
                {campaigns.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No campaigns yet.</p>}
            </Card>

            {creating && (
                <NewCampaignDrawer
                    lists={lists}
                    senders={senders}
                    emails={emails}
                    inboxes={inboxes}
                    reply_inbox_id={reply_inbox_id}
                    link_tags={link_tags}
                    segments={segments}
                    filter_options={filter_options}
                    paces={paces}
                    remembered={campaigns.length > 0}
                    onClose={() => setCreating(false)}
                />
            )}
        </AppLayout>
    );
}
