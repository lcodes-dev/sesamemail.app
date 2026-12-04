import { router, usePage } from '@inertiajs/react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Campaign, ContactList, TemplateVersion } from '@/types';

interface Props {
    campaign: Campaign;
    list: ContactList;
    version: TemplateVersion;
    recipients: { status: string; count: number }[];
    can_launch: boolean;
    can_edit: boolean;
}

export default function Show({ campaign, list, version, recipients, can_launch, can_edit }: Props) {
    const { base } = useWorkspace();
    const { errors } = usePage<{ errors: Record<string, string> }>().props;
    const path = `${base}/campaigns/${campaign.id}`;
    const unsent = campaign.status === 'draft' || campaign.status === 'scheduled';

    return (
        <AppLayout title={campaign.name} parent={{ label: 'Campaigns', href: `${base}/campaigns` }}>
            <PageHeader
                title={campaign.name}
                badge={<Pill status={campaign.status}>{campaign.status}</Pill>}
                actions={
                    <>
                        {can_edit && unsent && (
                            <Button variant="danger" onClick={() => router.delete(path)}>
                                Delete
                            </Button>
                        )}
                        {can_launch && campaign.status === 'draft' && (
                            <Button onClick={() => router.post(`${path}/launches`, {}, { preserveScroll: true })}>
                                {campaign.scheduled_at ? 'Schedule' : 'Launch'}
                            </Button>
                        )}
                    </>
                }
            />

            {errors.campaign && (
                <p className="mb-3 rounded-lg bg-bad-bg px-3.5 py-2.5 text-[13.5px] text-bad">{errors.campaign}</p>
            )}

            <div className="flex flex-col gap-3">
                <Card title="Details">
                    <dl className="m-0 grid grid-cols-[max-content_1fr] gap-x-6 gap-y-2 text-[13.5px]">
                        <dt className="text-ink-muted">List</dt>
                        <dd className="m-0">{list.name}</dd>
                        <dt className="text-ink-muted">From</dt>
                        <dd className="m-0 font-mono text-[13px]">{campaign.from_address}</dd>
                        <dt className="text-ink-muted">Email</dt>
                        <dd className="m-0">
                            v{version.number}: {campaign.subject_override ?? version.subject}
                        </dd>
                        <dt className="text-ink-muted">{campaign.started_at ? 'Started' : 'Starts'}</dt>
                        <dd className="m-0">
                            {campaign.started_at
                                ? dateTime(campaign.started_at)
                                : campaign.scheduled_at
                                  ? dateTime(campaign.scheduled_at)
                                  : 'When launched'}
                        </dd>
                    </dl>
                </Card>

                {!unsent && (
                    <Card title="Recipients" flush>
                        <table className="data-table">
                            <tbody>
                                {recipients.map((row) => (
                                    <tr key={row.status}>
                                        <td>
                                            <Pill status={row.status}>{row.status}</Pill>
                                        </td>
                                        <td className="text-right tabular-nums">{number(row.count)}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                        {recipients.length === 0 && (
                            <p className="m-0 px-3.5 py-4 text-ink-muted">Nobody on the list was subscribed.</p>
                        )}
                    </Card>
                )}
            </div>
        </AppLayout>
    );
}
