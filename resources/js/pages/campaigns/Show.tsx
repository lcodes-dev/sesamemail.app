import { router, useForm, usePage } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import EventPill from '@/components/EventPill';
import LinkCheckCard from '@/components/marketing/LinkCheckCard';
import SubjectResults from '@/components/marketing/SubjectResults';
import KeyValueList from '@/components/ui/KeyValueList';
import Notice from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { Campaign, ContactList, LinkCheck, Segment, TemplateVersion, VariantResult } from '@/types';

interface Props {
    campaign: Campaign;
    list: ContactList;
    version: TemplateVersion;
    recipients: { status: string; count: number }[];
    events: { event_type: string; count: number }[];
    failures: {
        email: string;
        attempts: number;
        last_error: string | null;
        updated_at: string;
    }[];
    send_rate: number | null;
    link_check: LinkCheck | null;
    segment: Segment | null;
    variants: VariantResult[];
}

export default function Show({
    campaign,
    list,
    version,
    recipients,
    events,
    failures,
    send_rate,
    link_check,
    segment,
    variants,
}: Props) {
    const { base } = useWorkspace();
    const { errors } = usePage().props;
    const path = `${base}/campaigns/${campaign.id}`;
    const unsent = campaign.status === 'draft' || campaign.status === 'scheduled';
    const live = ['scheduled', 'sending', 'paused'].includes(campaign.status);
    const waiting = unsent || (campaign.status === 'paused' && !campaign.started_at);
    const post = (action: string, data = {}) => router.post(`${path}/${action}`, data, { preserveScroll: true });
    const resume = (send_anyway: boolean) =>
        router.delete(`${path}/pause`, { data: { send_anyway }, preserveScroll: true });

    return (
        <AppLayout title={campaign.name} parent={{ label: 'Campaigns', href: `${base}/campaigns` }}>
            <PageHeader
                title={campaign.name}
                badge={<Pill status={campaign.status}>{label(campaign.status)}</Pill>}
                actions={
                    <>
                        {unsent && (
                            <Button variant="danger" onClick={() => router.delete(path)}>
                                Delete
                            </Button>
                        )}
                        {live && (
                            <Button variant="danger" onClick={() => post('cancellations')}>
                                Cancel remaining
                            </Button>
                        )}
                        {(campaign.status === 'sending' || campaign.status === 'scheduled') && (
                            <Button variant="secondary" onClick={() => post('pause')}>
                                Pause
                            </Button>
                        )}
                        {campaign.status === 'paused' && <Button onClick={() => resume(false)}>Resume</Button>}
                        {campaign.status === 'draft' && (
                            <Button onClick={() => post('launches')}>
                                {campaign.scheduled_at ? 'Schedule' : 'Launch'}
                            </Button>
                        )}
                    </>
                }
            />

            {campaign.status === 'paused' && campaign.pause_reason && (
                <Notice tone="warn" className="mb-3 text-ui text-warn">
                    {campaign.pause_reason}
                </Notice>
            )}

            {campaign.status === 'sending' && campaign.hold_reason && (
                <Notice tone="warn" className="mb-3 text-ui text-warn">
                    {campaign.hold_reason}
                </Notice>
            )}

            {errors.campaign && (
                <Notice tone="bad" className="mb-3 text-ui">
                    {errors.campaign}
                </Notice>
            )}

            {errors.links && (
                <Notice
                    tone="bad"
                    className="mb-3 text-ui"
                    action={
                        <Button
                            variant="secondary"
                            onClick={() =>
                                campaign.status === 'paused' ? resume(true) : post('launches', { send_anyway: true })
                            }
                        >
                            Send anyway
                        </Button>
                    }
                >
                    <span className="break-words">{errors.links}</span>
                </Notice>
            )}

            <div className="flex flex-col gap-3">
                {waiting && <LinkCheckCard check={link_check} path={path} />}
                <Card title="Details">
                    <KeyValueList
                        labelWidth="84px"
                        className="text-ui"
                        items={[
                            {
                                label: 'Sent to',
                                value: `${list.name}${segment ? ` · ${segment.name}` : campaign.audience_filter ? ' · Filtered' : ''}`,
                            },
                            {
                                label: 'From',
                                value: <span className="font-mono text-ui">{campaign.from_address}</span>,
                            },
                            {
                                label: 'Email',
                                value: `v${version.number}: ${campaign.subject_override ?? version.subject}`,
                            },
                            {
                                label: campaign.started_at ? 'Started' : 'Starts',
                                value: campaign.started_at
                                    ? dateTime(campaign.started_at)
                                    : campaign.scheduled_at
                                      ? dateTime(campaign.scheduled_at)
                                      : 'When launched',
                            },
                        ]}
                    />
                </Card>

                {variants.length > 1 && <SubjectResults campaign={campaign} variants={variants} path={path} />}

                {live && <Throttle path={path} rate={campaign.rate} sendRate={send_rate} />}

                {!unsent && (
                    <Card title="Recipients" flush>
                        <table className="data-table">
                            <tbody>
                                {recipients.map((row) => (
                                    <tr key={row.status}>
                                        <td>
                                            <Pill status={row.status}>{label(row.status)}</Pill>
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

                {events.length > 0 && (
                    <Card title="What happened next" flush>
                        <table className="data-table">
                            <tbody>
                                {events.map((row) => (
                                    <tr key={row.event_type}>
                                        <td>
                                            <EventPill type={row.event_type} />
                                        </td>
                                        <td className="text-right tabular-nums">{number(row.count)}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </Card>
                )}

                {failures.length > 0 && (
                    <Card
                        title="Didn’t go out"
                        description="SES turned these down or kept throttling them."
                        actions={
                            <>
                                <Button variant="secondary" onClick={() => post('discards')}>
                                    Discard
                                </Button>
                                <Button onClick={() => post('retries')}>Retry all</Button>
                            </>
                        }
                        flush
                    >
                        <table className="data-table">
                            <tbody>
                                {failures.map((failure) => (
                                    <tr key={failure.email}>
                                        <td>{failure.email}</td>
                                        <td className="text-ui text-ink-muted">{failure.last_error}</td>
                                        <td className="text-right text-ui whitespace-nowrap text-ink-muted">
                                            {dateTime(failure.updated_at)}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </Card>
                )}
            </div>
        </AppLayout>
    );
}

function Throttle({ path, rate, sendRate }: { path: string; rate: number; sendRate: number | null }) {
    const form = useForm({ rate });
    const max = Math.max(1, Math.floor(sendRate ?? 50));

    return (
        <Card
            title="Pace"
            footer={
                <Button
                    onClick={() => form.put(path, { preserveScroll: true })}
                    disabled={form.processing || form.data.rate === rate}
                >
                    Save pace
                </Button>
            }
        >
            <label className="flex flex-col gap-2 text-ui">
                <span>
                    <b className="tabular-nums">{form.data.rate}</b> emails a second
                    {sendRate !== null && (
                        <span className="text-ink-muted">
                            {' '}
                            · leaves {Math.max(0, sendRate - form.data.rate).toFixed(1)} a second for transactional mail
                        </span>
                    )}
                </span>
                <input
                    type="range"
                    min={1}
                    max={max}
                    step={1}
                    value={form.data.rate}
                    onChange={(event) => form.setData('rate', Number(event.target.value))}
                />
                {form.errors.rate && <span className="text-xs text-bad">{form.errors.rate}</span>}
            </label>
        </Card>
    );
}
