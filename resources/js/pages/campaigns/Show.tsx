import { Link, router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import DeleteDialog from '@/components/ui/DeleteDialog';
import SettingRow from '@/components/ui/SettingRow';
import type { DeliveryStats } from '@/components/deliverability/Monitoring';
import { percent } from '@/components/Stats';
import { ProgressCard, SendingRows, type Delivery, type Placement } from '@/components/marketing/CampaignWarmUp';
import LinkCheckCard from '@/components/marketing/LinkCheckCard';
import SubjectResults from '@/components/marketing/SubjectResults';
import KeyValueList from '@/components/ui/KeyValueList';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number, people } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { Campaign, ContactList, LinkCheck, Paces, Segment, TemplateVersion, VariantResult } from '@/types';

interface Props {
    campaign: Campaign;
    /** Another app sends the campaign when it has no list and version. */
    list: ContactList | null;
    version: TemplateVersion | null;
    recipients: { status: string; count: number }[];
    /** What became of it since it started. */
    results: DeliveryStats | null;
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
    paces: Paces;
    delivery: Delivery | null;
    placements: Placement[];
    last_mailboxes: string[];
}

export default function Show({
    campaign,
    list,
    version,
    recipients,
    results,
    failures,
    send_rate,
    link_check,
    segment,
    variants,
    paces,
    delivery,
    placements,
    last_mailboxes,
}: Props) {
    const { base } = useWorkspace();
    const { errors } = usePage().props;
    const [deleting, setDeleting] = useState(false);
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
                        <Menu
                            label="More for this campaign"
                            items={[{ label: 'Delete campaign', danger: true, onSelect: () => setDeleting(true) }]}
                        />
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
                    <span className="wrap-break-word">{errors.links}</span>
                </Notice>
            )}

            <div className="flex flex-col gap-3">
                {campaign.status !== 'cancelled' && (
                    <ProgressCard campaign={campaign} delivery={delivery} paces={paces} path={path} />
                )}
                {waiting && version && <LinkCheckCard check={link_check} path={path} />}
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

                {campaign.started_at && (
                    <Card title="Results" flush>
                        <dl className="m-0 grid grid-cols-2 sm:grid-cols-4">
                            {(
                                [
                                    ['Delivered', number(results?.delivered ?? 0)],
                                    ['Opened', percent(results?.opened ?? 0, results?.delivered ?? 0, 0)],
                                    ['Clicked', percent(results?.clicked ?? 0, results?.delivered ?? 0, 0)],
                                    ['Unsubscribed', number(results?.unsubscribed ?? 0)],
                                ] as const
                            ).map(([name, value]) => (
                                <div
                                    key={name}
                                    className="flex items-baseline justify-between gap-2 border-divider px-3.5 py-3 not-first:sm:border-l max-sm:even:border-l max-sm:nth-[n+3]:border-t"
                                >
                                    <dt className="text-ui text-ink-muted">{name}</dt>
                                    <dd className="m-0 font-display text-xl font-extrabold tabular-nums">{value}</dd>
                                </div>
                            ))}
                        </dl>
                    </Card>
                )}

                {variants.length > 1 && <SubjectResults campaign={campaign} variants={variants} path={path} />}

                <Card flush>
                    <SettingRow
                        group
                        label={unsent ? 'More options' : 'More'}
                        value={unsent || live ? 'Speed, inbox test, details' : 'Details'}
                    >
                        {(unsent || live) && (
                            <SendingRows
                                campaign={campaign}
                                path={path}
                                sendRate={send_rate}
                                placements={placements}
                                mailboxes={last_mailboxes}
                            />
                        )}
                        <div className="border-b border-divider px-3.5 py-3 last:border-b-0">
                            <KeyValueList
                                labelWidth="84px"
                                className="text-ui"
                                items={[
                                    {
                                        label: 'Sent to',
                                        value: list
                                            ? `${list.name}${segment ? ` · ${segment.name}` : campaign.audience_filter ? ' · Filtered' : ''}`
                                            : `${people(campaign.total)} your app chose`,
                                    },
                                    {
                                        label: 'From',
                                        value: <span className="font-mono text-ui">{campaign.from_address}</span>,
                                    },
                                    version
                                        ? {
                                              label: 'Email',
                                              value: (
                                                  <Link href={`${base}/templates/${version.template_id}`}>
                                                      v{version.number}: {campaign.subject_override ?? version.subject}
                                                  </Link>
                                              ),
                                          }
                                        : { label: 'Sent by', value: 'Your app, through the API' },
                                    {
                                        label: campaign.started_at ? 'Started' : 'Starts',
                                        value: campaign.started_at
                                            ? dateTime(campaign.started_at)
                                            : campaign.scheduled_at
                                              ? dateTime(campaign.scheduled_at)
                                              : 'When launched',
                                    },
                                    ...(list?.archive_enabled
                                        ? [
                                              {
                                                  label: 'Archive',
                                                  value: (
                                                      <span className="flex items-center gap-2">
                                                          {campaign.published_at && campaign.started_at ? (
                                                              <a
                                                                  href={`/a/${list.archive_slug}/${campaign.id}`}
                                                                  target="_blank"
                                                                  rel="noreferrer"
                                                              >
                                                                  Published
                                                              </a>
                                                          ) : campaign.published_at ? (
                                                              'Published when it starts'
                                                          ) : (
                                                              'Not published'
                                                          )}
                                                          <Button
                                                              variant="secondary"
                                                              onClick={() =>
                                                                  campaign.published_at
                                                                      ? router.delete(`${path}/publication`)
                                                                      : router.post(`${path}/publication`)
                                                              }
                                                          >
                                                              {campaign.published_at ? 'Take out' : 'Publish'}
                                                          </Button>
                                                      </span>
                                                  ),
                                              },
                                          ]
                                        : []),
                                ]}
                            />
                        </div>
                        {!unsent && (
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
                        )}
                    </SettingRow>
                </Card>
            </div>
            {deleting && (
                <DeleteDialog
                    title={`Delete ${campaign.name}?`}
                    lead={deleteLead(campaign)}
                    path={path}
                    onClose={() => setDeleting(false)}
                />
            )}
        </AppLayout>
    );
}

function deleteLead({ status, started_at }: Campaign) {
    if (!started_at) {
        return 'It hasn’t gone out to anybody. This can’t be undone.';
    }

    return ['sending', 'paused'].includes(status)
        ? 'It stops right away, and everybody still waiting won’t get it. Its results are deleted too. This can’t be undone.'
        : 'Its results are deleted too. This can’t be undone.';
}
