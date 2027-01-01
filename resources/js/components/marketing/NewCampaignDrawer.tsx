import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import PacePicker from '@/components/deliverability/PacePicker';
import { goesOut, useEstimate } from '@/components/marketing/CampaignWarmUp';
import CreateList from '@/components/marketing/CreateList';
import FilterEditor, { blank, useFilterPreview } from '@/components/marketing/FilterEditor';
import SubjectTestEditor, { subjectTestValue } from '@/components/marketing/SubjectTest';
import LinkTagsEditor, { linkTagsValue } from '@/components/marketing/LinkTags';
import WriteEmail from '@/components/marketing/WriteEmail';
import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField } from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import RadioCards from '@/components/ui/RadioCards';
import SettingRow, { SettingRows, useOpenRow } from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { day, number, people as peopleOf } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type {
    ApprovedEmail,
    AudienceFilter,
    Campaign,
    ChosenPace,
    FilterOptions,
    LinkTags,
    Paces,
    Segment,
    SenderOption,
    SubjectTest,
    VariantResult,
} from '@/types';

export interface CampaignAudience {
    id: string;
    name: string;
    from_address: string | null;
    subscribed: number;
    archive_enabled: boolean;
}

/** Which row a problem belongs to. */
const where: Record<string, [group: 'rows' | 'options', row: string]> = {
    list_id: ['rows', 'list'],
    segment_id: ['rows', 'list'],
    filter: ['rows', 'list'],
    links: ['rows', 'email'],
    template_version_id: ['rows', 'email'],
    from_address: ['rows', 'from'],
    scheduled_at: ['rows', 'when'],
    pace: ['rows', 'pace'],
    subject_test: ['options', 'subject'],
    reply_inbox_id: ['options', 'replies'],
    link_tags: ['options', 'tags'],
    subject_override: ['options', 'subject_line'],
    name: ['options', 'name'],
};

const times = Array.from({ length: 48 }, (_, slot) =>
    [Math.floor(slot / 2), (slot % 2) * 30].map((part) => String(part).padStart(2, '0')).join(':'),
);
const weekday = new Intl.DateTimeFormat('en', { weekday: 'short', month: 'short', day: 'numeric' });

function localDate(offsetDays = 0) {
    const date = new Date(Date.now() + offsetDays * 86_400_000);

    return [date.getFullYear(), date.getMonth() + 1, date.getDate()]
        .map((part) => String(part).padStart(2, '0'))
        .join('-');
}

function tomorrow() {
    return localDate(1);
}

function localParts(value: string) {
    const date = new Date(value);
    const pad = (part: number) => String(part).padStart(2, '0');

    return {
        date: `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`,
        time: `${pad(date.getHours())}:${pad(date.getMinutes())}`,
    };
}

export default function NewCampaignDrawer({
    lists,
    senders,
    emails,
    inboxes,
    reply_inbox_id,
    link_tags,
    segments,
    filter_options,
    paces,
    remembered,
    campaign,
    variants = [],
    onClose,
}: {
    lists: CampaignAudience[];
    senders: SenderOption[];
    emails: ApprovedEmail[];
    inboxes: { id: string; name: string }[];
    reply_inbox_id: string | null;
    link_tags: LinkTags;
    segments: Segment[];
    filter_options: FilterOptions;
    paces: Paces;
    remembered: boolean;
    campaign?: Campaign;
    variants?: VariantResult[];
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const editing = Boolean(campaign);
    const addresses = senders
        .filter((sender) => sender.verified)
        .flatMap((sender) => sender.addresses.map((address) => ({ address, sender })));
    const fromFor = (list?: CampaignAudience) =>
        addresses.find(({ address }) => address === list?.from_address)?.address ?? addresses[0]?.address ?? '';
    const scheduled = campaign?.scheduled_at ? localParts(campaign.scheduled_at) : null;
    const [later, setLater] = useState(scheduled !== null);
    const [when, setWhen] = useState(scheduled ?? { date: tomorrow(), time: '09:00' });
    const timeChoices = times.includes(when.time) ? times : [...times, when.time].sort();
    const initialSubjects = [...variants].sort((a, b) => a.position - b.position).map((variant) => variant.subject);
    const initialSubjectTest: SubjectTest | null =
        campaign?.subject_test && initialSubjects.length > 0
            ? { subjects: initialSubjects, hours: campaign.subject_test.hours, by: campaign.subject_test.by }
            : null;
    const initialLinkTags = campaign ? (campaign.link_tags ?? { ...link_tags, mode: 'off' as const }) : link_tags;
    const form = useForm({
        name: campaign?.name ?? '',
        list_id: campaign?.list_id ?? lists[0]?.id ?? '',
        segment_id: campaign?.segment_id ?? (null as string | null),
        filter: campaign?.audience_filter ?? (null as AudienceFilter | null),
        from_address: campaign?.from_address ?? fromFor(lists[0]),
        template_version_id: campaign?.template_version_id ?? emails[0]?.version_id ?? '',
        subject_override: campaign?.subject_override ?? '',
        reply_inbox_id: campaign ? campaign.reply_inbox_id : remembered ? reply_inbox_id : (inboxes[0]?.id ?? null),
        skip_unengaged: campaign ? (campaign.skip_unengaged ?? true) : true,
        subject_test: initialSubjectTest,
        link_tags: initialLinkTags,
        pace: campaign?.pace
            ? ({ name: campaign.pace, custom: null, for_sender: false } satisfies ChosenPace)
            : (null as ChosenPace | null),
        publish: Boolean(campaign?.published_at),
        send_anyway: false,
    });
    const rows = useOpenRow();
    const options = useOpenRow();
    const [writing, setWriting] = useState(false);
    const replyInbox = inboxes.find((inbox) => inbox.id === form.data.reply_inbox_id);
    const errors: Partial<Record<string, string>> = form.errors;
    const list = lists.find((list) => list.id === form.data.list_id);
    const email = emails.find((email) => email.version_id === form.data.template_version_id);
    const segment = segments.find((segment) => segment.id === form.data.segment_id);
    const mine = segments.filter((segment) => segment.list_id === form.data.list_id);
    const reach = useFilterPreview(form.data.list_id, segment?.filter ?? form.data.filter);
    const name = form.data.name.trim() || (email?.template ?? '');
    const at = new Date(`${when.date}T${when.time}`);
    const ready = list && email && form.data.from_address !== '';

    const people = (reach.preview?.count ?? 0) - (form.data.skip_unengaged ? (reach.preview?.inactive ?? 0) : 0);

    const { estimate, waiting } = useEstimate({
        from_address: form.data.from_address,
        people: reach.preview?.providers ?? null,
        starts_at: later ? at.toISOString() : null,
        pace: form.data.pace,
    });
    const sender = addresses.find(({ address }) => address === form.data.from_address)?.sender.name ?? '';
    const firstTime = estimate !== null && estimate.pace === null;
    const unasked = !editing && firstTime && form.data.pace === null;
    const pace: ChosenPace = form.data.pace ?? {
        name: estimate?.pace ?? 'moderate',
        custom: estimate?.custom ?? null,
        for_sender: true,
    };
    const slow = estimate !== null && (estimate.days > 1 || !estimate.finishes_at);

    const subjectProblem = Object.entries(errors).find(([field]) => field.startsWith('subject_test'))?.[1];

    const pickEmail = (id: string) => {
        form.setData((data) => ({ ...data, template_version_id: id, send_anyway: false }));
        form.clearErrors();
    };

    const submit = (launch = true) => {
        form.transform((data) => ({
            ...data,
            name,
            subject_override: data.subject_override.trim() || null,
            scheduled_at: later ? at.toISOString() : null,
            launch: editing ? false : launch,
            subject_test: data.subject_test && {
                ...data.subject_test,
                subjects: data.subject_test.subjects.filter((line) => line.trim() !== ''),
            },
        }));
        const onError = (problems: Record<string, string>) => {
            const field = Object.keys(problems)[0]?.split('.')[0];
            const [group, row] = where[field] ?? [];
            if (group === 'options') {
                rows.show('options');
                options.show(row);
            } else if (row) {
                rows.show(row);
            }
        };
        if (campaign) {
            form.put(`${base}/campaigns/${campaign.id}/draft`, {
                preserveScroll: true,
                preserveState: true,
                onError,
                onSuccess: onClose,
            });
        } else {
            form.post(`${base}/campaigns`, { onError });
        }
    };

    const timing = (
        <>
            <SettingRow
                label="When"
                value={later ? `${weekday.format(at)}, ${when.time}` : 'Right away'}
                problem={Boolean(errors.scheduled_at)}
                {...rows.row('when')}
            >
                <Tabs
                    fullWidth
                    options={{ now: 'Right away', later: 'Pick a time' }}
                    value={later ? 'later' : 'now'}
                    onChange={(choice) => setLater(choice === 'later')}
                />
                {later && (
                    <>
                        <div className="grid grid-cols-[1fr_7rem] gap-2">
                            <input
                                type="date"
                                aria-label="Date"
                                value={when.date}
                                min={localDate()}
                                onChange={(event) => setWhen({ ...when, date: event.target.value })}
                                className="h-10 rounded-lg border border-line bg-surface px-3 text-ui outline-none focus:border-primary"
                            />
                            <select
                                aria-label="Time"
                                value={when.time}
                                onChange={(event) => setWhen({ ...when, time: event.target.value })}
                                className="h-10 rounded-lg border border-line bg-surface px-3 text-ui outline-none focus:border-primary"
                            >
                                {timeChoices.map((time) => (
                                    <option key={time}>{time}</option>
                                ))}
                            </select>
                        </div>
                        <span className="text-xs text-ink-muted">
                            Your time ({Intl.DateTimeFormat().resolvedOptions().timeZone})
                        </span>
                    </>
                )}
                <Problem>{errors.scheduled_at}</Problem>
            </SettingRow>
            {!unasked && estimate && (slow || firstTime || Boolean(errors.pace)) && (
                <SettingRow
                    label={
                        <span className="flex items-center gap-2">
                            <Icon name="clock" className="size-4" />
                            {goesOut(estimate)}
                        </span>
                    }
                    name="Warm-up"
                    info={
                        <span>
                            {firstTime
                                ? `${sender} is new to newsletters, so we start slowly with each provider.`
                                : `Providers distrust a sudden jump, so each one gets a little more from ${sender} every day.`}
                        </span>
                    }
                    {...rows.row('pace')}
                >
                    <PacePicker
                        paces={paces}
                        pace={pace}
                        sender={sender}
                        reached={estimate.reached}
                        canDiffer={!firstTime}
                        onChange={(pace) => form.setData('pace', pace)}
                    />
                    <Problem>{errors.pace}</Problem>
                </SettingRow>
            )}
        </>
    );

    return (
        <FormDrawer
            title={editing ? 'Edit campaign' : 'New campaign'}
            onClose={onClose}
            onSubmit={() => submit(true)}
            submitLabel={
                editing
                    ? 'Save changes'
                    : reach.preview
                      ? later
                          ? `Schedule for ${peopleOf(people)}`
                          : `Send to ${peopleOf(people)}`
                      : later
                        ? 'Schedule'
                        : 'Send'
            }
            submitting={form.processing}
            disabled={
                !ready ||
                reach.problem !== null ||
                (!editing &&
                    (!reach.preview || waiting || unasked || (Boolean(errors.links) && !form.data.send_anyway)))
            }
            secondarySubmitLabel={editing ? undefined : 'Save draft'}
            onSecondarySubmit={editing ? undefined : () => submit(false)}
            secondaryDisabled={!ready || reach.problem !== null}
            footerTop={
                <>
                    {ready && reach.problem && <span className="text-xs text-bad">{reach.problem}</span>}
                    {errors.campaign && <span className="text-xs text-bad">{errors.campaign}</span>}
                    {errors.links && (
                        <>
                            <span className="text-xs wrap-break-word text-bad">{errors.links}</span>
                            <CheckboxField
                                label="Send anyway"
                                checked={form.data.send_anyway}
                                onChange={(event) => form.setData('send_anyway', event.target.checked)}
                            />
                        </>
                    )}
                </>
            }
        >
            <SettingRows>
                <SettingRow
                    label="Send to"
                    value={
                        list
                            ? `${list.name}${segment ? ` · ${segment.name}` : form.data.filter ? ' · Filtered' : ''}${reach.preview ? ` · ${peopleOf(reach.preview.count)}` : ''}`
                            : 'Create a list'
                    }
                    problem={!list || Boolean(errors.segment_id ?? errors.filter)}
                    {...rows.row('list')}
                >
                    {lists.length > 0 && (
                        <Select
                            label="List"
                            icon="audience"
                            value={form.data.list_id}
                            onChange={(id) =>
                                form.setData((data) => ({
                                    ...data,
                                    list_id: id,
                                    segment_id: null,
                                    filter: null,
                                    from_address: fromFor(lists.find((list) => list.id === id)),
                                }))
                            }
                            options={lists.map((list) => ({
                                value: list.id,
                                label: `${list.name} · ${number(list.subscribed)} subscribed`,
                            }))}
                        />
                    )}
                    <CreateList
                        senders={senders}
                        startOpen={lists.length === 0}
                        onCreated={(id) =>
                            form.setData((data) => ({ ...data, list_id: id, segment_id: null, filter: null }))
                        }
                    />
                    {list?.subscribed === 0 && (
                        <span className="text-ui text-warn">
                            Nobody’s on it yet.{' '}
                            <Link href={`${base}/contact-lists/${list.id}`} className="font-semibold text-ink">
                                Add people
                            </Link>
                        </span>
                    )}
                    {list && list.subscribed > 0 && (
                        <Tabs
                            fullWidth
                            options={{
                                all: 'Everyone',
                                ...(mine.length > 0 ? { segment: 'A segment' } : {}),
                                filter: 'A filter',
                            }}
                            value={form.data.segment_id ? 'segment' : form.data.filter ? 'filter' : 'all'}
                            onChange={(choice) =>
                                form.setData((data) => ({
                                    ...data,
                                    segment_id: choice === 'segment' ? mine[0].id : null,
                                    filter: choice === 'filter' ? blank : null,
                                }))
                            }
                        />
                    )}
                    {segment && (
                        <RadioCards
                            name="segment"
                            value={segment.id}
                            onChange={(id) => form.setData('segment_id', id)}
                            options={mine.map((segment) => ({ value: segment.id, title: segment.name }))}
                        />
                    )}
                    {form.data.filter && (
                        <FilterEditor
                            filter={form.data.filter}
                            options={filter_options}
                            onChange={(filter) => form.setData('filter', filter)}
                        />
                    )}
                    <Problem>{errors.list_id ?? errors.segment_id ?? errors.filter}</Problem>
                </SettingRow>
                <SettingRow
                    label="Email"
                    value={email?.template ?? 'Write one'}
                    problem={!email || Boolean(errors.links)}
                    {...rows.row('email')}
                >
                    <div role="radiogroup" aria-label="Approved emails" className="flex flex-col gap-0.5">
                        {emails.map((option) => (
                            <label
                                key={option.version_id}
                                className="flex cursor-pointer items-center gap-3 rounded-control px-2.5 py-2 hover:bg-fill has-checked:bg-fill"
                            >
                                <input
                                    type="radio"
                                    name="email"
                                    className="accent-primary"
                                    checked={option.version_id === form.data.template_version_id}
                                    onChange={() => pickEmail(option.version_id)}
                                />
                                <span className="min-w-0 flex-1 text-ui">
                                    <b className="block truncate font-semibold">{option.template}</b>
                                    <span className="block truncate text-ink-muted">{option.subject}</span>
                                </span>
                                {option.approved_at && (
                                    <span className="flex-none text-ui text-ink-muted">
                                        Edited {day(option.approved_at)}
                                    </span>
                                )}
                            </label>
                        ))}
                    </div>
                    <button
                        type="button"
                        onClick={() => setWriting(true)}
                        className="flex cursor-pointer items-center gap-2 self-start border-0 bg-transparent p-0 text-ui font-semibold text-ink"
                    >
                        <Icon name="plus" className="size-4" />
                        Write a new one
                    </button>
                    <Problem>{errors.template_version_id}</Problem>
                </SettingRow>
                <SettingRow
                    label="From"
                    value={form.data.from_address || 'Verify a sender first'}
                    problem={!form.data.from_address || Boolean(errors.from_address)}
                    {...rows.row('from')}
                >
                    {addresses.length === 0 ? (
                        <Empty href={`${base}/identities`}>Verify a sender first.</Empty>
                    ) : (
                        <Select
                            label="From"
                            icon="senders"
                            value={form.data.from_address}
                            onChange={(address) => form.setData('from_address', address)}
                            options={addresses.map(({ address }) => ({ value: address, label: address }))}
                        />
                    )}
                    <Problem>{errors.from_address}</Problem>
                </SettingRow>
                {!unasked && timing}
            </SettingRows>

            {unasked && (
                <>
                    <div className="flex flex-col gap-3 rounded-card border border-primary bg-warn-bg p-3.5">
                        <h3 className="m-0 font-display text-[15px] font-bold">
                            Has {sender} sent newsletters before?
                        </h3>
                        <div className="grid grid-cols-2 gap-2.5">
                            {(
                                [
                                    ['moderate', 'No', 'We’ll start slowly'],
                                    ['aggressive', 'Yes', 'We’ll send at full speed'],
                                ] as const
                            ).map(([name, answer, then]) => (
                                <button
                                    key={name}
                                    type="button"
                                    onClick={() => form.setData('pace', { name, custom: null, for_sender: true })}
                                    className="flex h-[76px] cursor-pointer flex-col items-center justify-center rounded-control border border-b-2 border-primary bg-surface text-ink hover:bg-fill"
                                >
                                    <b className="text-base">{answer}</b>
                                    <span className="text-ui text-ink-muted">{then}</span>
                                </button>
                            ))}
                        </div>
                    </div>
                    <SettingRows>{timing}</SettingRows>
                </>
            )}

            {!unasked && (
                <SettingRows>
                    <SettingRow
                        group
                        label="More options"
                        value={[
                            form.data.subject_test && 'A/B test',
                            form.data.skip_unengaged ? 'Inactive people skipped' : 'Inactive people included',
                            form.data.link_tags.mode === 'off' ? 'links not tagged' : 'links tagged',
                        ]
                            .filter(Boolean)
                            .join(', ')}
                        {...rows.row('options')}
                    >
                        <SettingRow
                            label="A/B test"
                            info={
                                <span>
                                    Try two subject lines on a small group first. The better one goes to everyone else.
                                </span>
                            }
                            value={subjectTestValue(form.data.subject_test)}
                            problem={Boolean(subjectProblem)}
                            {...options.row('subject')}
                        >
                            <SubjectTestEditor
                                test={form.data.subject_test}
                                list={form.data.list_id || null}
                                subject={email?.subject ?? ''}
                                people={people}
                                onChange={(test) => form.setData('subject_test', test)}
                            />
                            <Problem>{subjectProblem}</Problem>
                        </SettingRow>
                        <SettingRow
                            label="Inactive people"
                            info={
                                <span>
                                    Mailing people who never open can send your emails to spam. These got 5 or more
                                    campaigns in 6 months and opened none.
                                </span>
                            }
                            value={form.data.skip_unengaged ? 'Skipped (no opens in 6 months)' : 'Included'}
                            {...options.row('inactive')}
                        >
                            <Tabs
                                fullWidth
                                options={{ skip: 'Skip them', include: 'Include them' }}
                                value={form.data.skip_unengaged ? 'skip' : 'include'}
                                onChange={(choice) => form.setData('skip_unengaged', choice === 'skip')}
                            />
                        </SettingRow>
                        {inboxes.length > 0 && (
                            <SettingRow
                                label="Replies"
                                info={<span>When someone answers this email, you see it there.</span>}
                                value={replyInbox ? `Go to ${replyInbox.name}` : 'Go to the From address'}
                                problem={Boolean(errors.reply_inbox_id)}
                                {...options.row('replies')}
                            >
                                <RadioCards
                                    name="replies"
                                    value={form.data.reply_inbox_id ?? ''}
                                    onChange={(id) => form.setData('reply_inbox_id', id || null)}
                                    options={[
                                        ...inboxes.map((inbox) => ({ value: inbox.id, title: inbox.name })),
                                        { value: '', title: `${form.data.from_address || 'the From address'}` },
                                    ]}
                                />
                                <Problem>{errors.reply_inbox_id}</Problem>
                            </SettingRow>
                        )}
                        {list?.archive_enabled && (
                            <SettingRow
                                label="Archive"
                                info={<span>This email also appears on your public archive page.</span>}
                                value={form.data.publish ? 'Published' : 'Not published'}
                                {...options.row('archive')}
                            >
                                <CheckboxField
                                    label="Publish it in the archive when it starts"
                                    checked={form.data.publish}
                                    onChange={(event) => form.setData('publish', event.target.checked)}
                                />
                            </SettingRow>
                        )}
                        <SettingRow
                            label="Link tags"
                            info={
                                <span>
                                    Added to every link, so your analytics can tell which visits came from this email.
                                </span>
                            }
                            value={linkTagsValue(form.data.link_tags)}
                            problem={Boolean(errors.link_tags)}
                            {...options.row('tags')}
                        >
                            <LinkTagsEditor
                                tags={form.data.link_tags}
                                campaign={name}
                                onChange={(tags) => form.setData('link_tags', tags)}
                            />
                            <Problem>{errors.link_tags}</Problem>
                        </SettingRow>
                        <SettingRow
                            label="Subject line"
                            info={<span>Replaces the email’s own subject line for this campaign.</span>}
                            value={form.data.subject_override.trim() || email?.subject || 'Email subject'}
                            problem={Boolean(errors.subject_override)}
                            {...options.row('subject_line')}
                        >
                            <Field
                                label="Subject line"
                                placeholder={email?.subject}
                                value={form.data.subject_override}
                                maxLength={998}
                                onChange={(event) => form.setData('subject_override', event.target.value)}
                                error={errors.subject_override}
                            />
                        </SettingRow>
                        <SettingRow
                            label="Name"
                            info={<span>Only your team sees this name.</span>}
                            value={name}
                            problem={Boolean(errors.name)}
                            {...options.row('name')}
                        >
                            <Field
                                label="Name"
                                placeholder={email?.template}
                                value={form.data.name}
                                maxLength={255}
                                onChange={(event) => form.setData('name', event.target.value)}
                                error={errors.name}
                            />
                        </SettingRow>
                    </SettingRow>
                </SettingRows>
            )}
            {writing && (
                <WriteEmail
                    kind="marketing"
                    from={form.data.from_address}
                    list={form.data.list_id || null}
                    onUse={(id) => {
                        pickEmail(id);
                        setWriting(false);
                    }}
                    onClose={() => setWriting(false)}
                />
            )}
        </FormDrawer>
    );
}

function Problem({ children }: { children?: string }) {
    return children ? <span className="text-xs text-bad">{children}</span> : null;
}

function Select({
    label,
    icon,
    value,
    onChange,
    options,
}: {
    label: string;
    icon: 'audience' | 'senders';
    value: string;
    onChange: (value: string) => void;
    options: { value: string; label: string }[];
}) {
    return (
        <span className="relative flex items-center">
            <Icon name={icon} className="pointer-events-none absolute left-3 size-4 text-ink-muted" />
            <select
                aria-label={label}
                value={value}
                onChange={(event) => onChange(event.target.value)}
                className="h-10 w-full cursor-pointer rounded-control border border-line bg-surface pr-3 pl-9 text-ui font-semibold text-ink outline-none focus:border-primary"
            >
                {options.map((option) => (
                    <option key={option.value} value={option.value}>
                        {option.label}
                    </option>
                ))}
            </select>
        </span>
    );
}

function Empty({ href, children }: { href: string; children: React.ReactNode }) {
    return (
        <Link href={href} className="rounded-control border border-dashed border-line px-3 py-2.5 text-ui text-ink">
            {children}
        </Link>
    );
}
