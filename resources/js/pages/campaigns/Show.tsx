import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import DeleteDialog from '@/components/ui/DeleteDialog';
import Dialog from '@/components/ui/Dialog';
import Field from '@/components/ui/Field';
import KeyValueList from '@/components/ui/KeyValueList';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import SettingRow from '@/components/ui/SettingRow';
import type { DeliveryStats } from '@/components/deliverability/Monitoring';
import { percent } from '@/components/Stats';
import CampaignRecipients, {
    type RecipientRow,
    type RecipientSummary,
} from '@/components/marketing/CampaignRecipients';
import { ProgressCard, SendingRows, type Delivery, type Placement } from '@/components/marketing/CampaignWarmUp';
import LinkCheckCard from '@/components/marketing/LinkCheckCard';
import NewCampaignDrawer, { type CampaignAudience } from '@/components/marketing/NewCampaignDrawer';
import SubjectResults from '@/components/marketing/SubjectResults';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number, people } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type {
    ApprovedEmail,
    Campaign,
    ContactList,
    FilterOptions,
    LinkCheck,
    Paces,
    Segment,
    SenderOption,
    TemplateVersion,
    VariantResult,
} from '@/types';

interface EditOptions {
    lists: CampaignAudience[];
    senders: SenderOption[];
    emails: ApprovedEmail[];
    inboxes: { id: string; name: string }[];
    segments: Segment[];
    filter_options: FilterOptions;
}

interface Props {
    campaign: Campaign;
    /** Another app sends the campaign when it has no list and version. */
    list: ContactList | null;
    version: TemplateVersion | null;
    /** What became of it since it started. */
    results: DeliveryStats | null;
    send_rate: number | null;
    link_check: LinkCheck | null;
    segment: Segment | null;
    variants: VariantResult[];
    paces: Paces;
    delivery: Delivery | null;
    placements: Placement[];
    last_mailboxes: string[];
    editable: boolean;
    edit_options?: EditOptions | null;
    recipient_summary?: RecipientSummary;
    recipient_rows?: { data: RecipientRow[] };
}

const defaultLinkTags = {
    mode: 'off' as const,
    source: 'newsletter',
    medium: 'email',
    campaign: '',
    positions: false,
    everywhere: false,
};

export default function Show({
    campaign,
    list,
    version,
    results,
    send_rate,
    link_check,
    segment,
    variants,
    paces,
    delivery,
    placements,
    last_mailboxes,
    editable,
    edit_options,
    recipient_summary,
    recipient_rows,
}: Props) {
    const { base } = useWorkspace();
    const page = usePage();
    const { errors } = page.props;
    const userEmail = page.props.user?.email ?? '';
    const [deleting, setDeleting] = useState(false);
    const [editing, setEditing] = useState(false);
    const [testing, setTesting] = useState(false);
    const path = `${base}/campaigns/${campaign.id}`;
    const unsent = campaign.status === 'draft' || campaign.status === 'scheduled';
    const live = ['scheduled', 'sending', 'paused'].includes(campaign.status);
    const waiting = unsent || (campaign.status === 'paused' && !campaign.started_at);
    const relayed = campaign.list_id === null || campaign.template_version_id === null;
    const post = (action: string, data = {}) => router.post(`${path}/${action}`, data, { preserveScroll: true });
    const resume = (send_anyway: boolean) =>
        router.delete(`${path}/pause`, { data: { send_anyway }, preserveScroll: true });
    const openEdit = () => {
        if (edit_options) {
            setEditing(true);
            return;
        }
        router.reload({ only: ['edit_options'], onSuccess: () => setEditing(true) });
    };
    const testSubject = `[Test] ${campaign.subject_override ?? variants[0]?.subject ?? version?.subject ?? campaign.name}`;
    const menuItems = [
        ...(!relayed ? [{ label: 'Duplicate', onSelect: () => post('duplicates') }] : []),
        ...(!relayed && ['sending', 'scheduled', 'completed', 'paused'].includes(campaign.status)
            ? [{ label: 'Send test', onSelect: () => setTesting(true) }]
            : []),
        { label: 'Delete campaign', danger: true, onSelect: () => setDeleting(true) },
    ];

    return (
        <AppLayout title={campaign.name} parent={{ label: 'Campaigns', href: `${base}/campaigns` }}>
            <PageHeader
                title={campaign.name}
                badge={<Pill status={campaign.status}>{label(campaign.status)}</Pill>}
                actions={
                    <>
                        <Menu label="More for this campaign" items={menuItems} />
                        {campaign.status === 'draft' && !relayed && (
                            <Button variant="secondary" onClick={() => setTesting(true)}>
                                Send test
                            </Button>
                        )}
                        {editable && (
                            <Button variant="secondary" onClick={openEdit}>
                                Edit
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
                        {live && (
                            <Button variant="danger" onClick={() => post('cancellations')}>
                                Cancel remaining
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

                {campaign.started_at && recipient_summary && recipient_rows && (
                    <CampaignRecipients path={path} summary={recipient_summary} rows={recipient_rows} />
                )}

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
            {editing && edit_options && (
                <NewCampaignDrawer
                    lists={edit_options.lists}
                    senders={edit_options.senders}
                    emails={edit_options.emails}
                    inboxes={edit_options.inboxes}
                    reply_inbox_id={campaign.reply_inbox_id}
                    link_tags={campaign.link_tags ?? defaultLinkTags}
                    segments={edit_options.segments}
                    filter_options={edit_options.filter_options}
                    paces={paces}
                    remembered={false}
                    campaign={campaign}
                    variants={variants}
                    onClose={() => setEditing(false)}
                />
            )}
            {testing && (
                <TestSendDialog
                    path={path}
                    subject={testSubject}
                    from={campaign.from_address}
                    email={userEmail}
                    onClose={() => setTesting(false)}
                />
            )}
        </AppLayout>
    );
}

function TestSendDialog({
    path,
    subject,
    from,
    email,
    onClose,
}: {
    path: string;
    subject: string;
    from: string;
    email: string;
    onClose: () => void;
}) {
    const form = useForm({ email });
    const errors: Partial<Record<string, string>> = form.errors;
    const error = errors.email ?? errors.campaign;

    return (
        <Dialog
            title="Send test"
            lead="Send a copy to one inbox to see how it lands."
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button type="submit" form="campaign-test-send" disabled={form.processing}>
                        Send test
                    </Button>
                </>
            }
        >
            <form
                id="campaign-test-send"
                className="flex flex-col gap-3"
                onSubmit={(event) => {
                    event.preventDefault();
                    form.post(`${path}/test-sends`, {
                        preserveScroll: true,
                        preserveState: true,
                        onSuccess: onClose,
                    });
                }}
            >
                <Field
                    label="Send to"
                    type="email"
                    autoFocus
                    value={form.data.email}
                    onChange={(event) => form.setData('email', event.target.value)}
                    error={error}
                />
                <KeyValueList
                    labelWidth="68px"
                    className="text-ui"
                    items={[
                        { label: 'From', value: <span className="font-mono text-ui">{from}</span> },
                        { label: 'Subject', value: subject },
                    ]}
                />
            </form>
        </Dialog>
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
