import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import PacePicker, { PaceInfo, paceNames } from '@/components/deliverability/PacePicker';
import { ApplyTo, finish, useEstimate } from '@/components/marketing/CampaignWarmUp';
import FilterEditor, { blank, useFilterPreview } from '@/components/marketing/FilterEditor';
import SubjectTestEditor, { subjectTestValue } from '@/components/marketing/SubjectTest';
import LinkTagsEditor, { linkTagsValue } from '@/components/marketing/LinkTags';
import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField } from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import RadioCards from '@/components/ui/RadioCards';
import SettingRow, { SettingRows, useOpenRow } from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { day, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type {
    ApprovedEmail,
    AudienceFilter,
    ChosenPace,
    FilterOptions,
    LinkTags,
    Paces,
    Segment,
    SenderOption,
    SubjectTest,
} from '@/types';

export interface CampaignAudience {
    id: string;
    name: string;
    from_address: string | null;
    subscribed: number;
    archive_enabled: boolean;
}

const times = Array.from({ length: 48 }, (_, slot) =>
    [Math.floor(slot / 2), (slot % 2) * 30].map((part) => String(part).padStart(2, '0')).join(':'),
);
const weekday = new Intl.DateTimeFormat('en', { weekday: 'short', month: 'short', day: 'numeric' });

function tomorrow() {
    const date = new Date(Date.now() + 86_400_000);

    return [date.getFullYear(), date.getMonth() + 1, date.getDate()]
        .map((part) => String(part).padStart(2, '0'))
        .join('-');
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
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const addresses = senders
        .filter((sender) => sender.verified)
        .flatMap((sender) => sender.addresses.map((address) => ({ address, sender })));
    const fromFor = (list?: CampaignAudience) =>
        addresses.find(({ address }) => address === list?.from_address)?.address ?? addresses[0]?.address ?? '';
    const [later, setLater] = useState(false);
    const [when, setWhen] = useState({ date: tomorrow(), time: '09:00' });
    const form = useForm({
        name: '',
        list_id: lists[0]?.id ?? '',
        segment_id: null as string | null,
        filter: null as AudienceFilter | null,
        from_address: fromFor(lists[0]),
        template_version_id: emails[0]?.version_id ?? '',
        reply_inbox_id: remembered ? reply_inbox_id : (inboxes[0]?.id ?? null),
        skip_unengaged: true,
        subject_test: null as SubjectTest | null,
        link_tags,
        pace: null as ChosenPace | null,
        publish: false,
        send_anyway: false,
    });
    const rows = useOpenRow();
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

    const estimate = useEstimate({
        from_address: form.data.from_address,
        people: reach.preview?.providers ?? null,
        starts_at: later ? at.toISOString() : null,
        pace: form.data.pace,
    });
    const sender = addresses.find(({ address }) => address === form.data.from_address)?.sender.name ?? '';
    const firstTime = estimate !== null && estimate.pace === null;
    const pace = form.data.pace?.name ?? estimate?.pace ?? 'moderate';
    const ends = finish(estimate);

    const subjectProblem = Object.entries(errors).find(([field]) => field.startsWith('subject_test'))?.[1];

    const submit = () => {
        form.transform((data) => ({
            ...data,
            name,
            scheduled_at: later ? at.toISOString() : null,
            pace: data.pace ?? (firstTime ? { name: 'moderate' as const, custom: null, for_sender: true } : null),
            launch: true,
            subject_test: data.subject_test && {
                ...data.subject_test,
                subjects: data.subject_test.subjects.filter((line) => line.trim() !== ''),
            },
        }));
        form.post(`${base}/campaigns`);
    };

    return (
        <FormDrawer
            title="New campaign"
            onClose={onClose}
            onSubmit={submit}
            submitLabel={later ? 'Schedule' : 'Send now'}
            submitting={form.processing}
            disabled={!ready || reach.problem !== null || (Boolean(errors.links) && !form.data.send_anyway)}
            footerTop={
                <>
                    {ready && reach.problem && <span className="text-xs text-bad">{reach.problem}</span>}
                    {ready && reach.preview && (
                        <span className="text-ui">
                            <b>
                                {number(people)} {people === 1 ? 'person' : 'people'}
                            </b>
                            , {later ? `${weekday.format(at)} at ${when.time}` : 'right away'}
                            {ends && `, ${ends}`}
                        </span>
                    )}
                    {errors.campaign && <span className="text-xs text-bad">{errors.campaign}</span>}
                    {errors.links && (
                        <>
                            <span className="text-xs break-words text-bad">{errors.links}</span>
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
                            ? `${list.name}${segment ? ` · ${segment.name}` : form.data.filter ? ' · Filtered' : ''}`
                            : 'Create a list first'
                    }
                    problem={!list || Boolean(errors.segment_id ?? errors.filter)}
                    {...rows.row('list')}
                >
                    {lists.length === 0 ? (
                        <Empty href={`${base}/contact-lists`}>Create a list first.</Empty>
                    ) : (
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
                    {list && (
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
                    value={email ? `${email.template} v${email.number}` : 'Approve a template first'}
                    problem={!email || Boolean(errors.links)}
                    {...rows.row('email')}
                >
                    {emails.length === 0 && (
                        <Empty href={`${base}/templates`}>Approve a marketing template first.</Empty>
                    )}
                    {emails.map((option) => (
                        <label
                            key={option.version_id}
                            className="flex cursor-pointer items-center gap-3 rounded-control border border-line bg-surface px-3 py-2.5 has-checked:border-ink"
                        >
                            <input
                                type="radio"
                                name="email"
                                className="accent-ink"
                                checked={option.version_id === form.data.template_version_id}
                                onChange={() => {
                                    form.setData((data) => ({
                                        ...data,
                                        template_version_id: option.version_id,
                                        send_anyway: false,
                                    }));
                                    form.clearErrors();
                                }}
                            />
                            <span className="min-w-0 flex-1">
                                <b className="block text-ui">
                                    {option.template} v{option.number}
                                </b>
                                <span className="block truncate text-xs text-ink-muted">
                                    “{option.subject}”{option.approved_at && ` · approved ${day(option.approved_at)}`}
                                </span>
                            </span>
                            <a
                                href={`${base}/templates/${option.template_id}`}
                                target="_blank"
                                rel="noreferrer"
                                className="text-ui font-semibold text-ink"
                            >
                                Preview
                            </a>
                        </label>
                    ))}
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
                                    min={new Date().toISOString().slice(0, 10)}
                                    onChange={(event) => setWhen({ ...when, date: event.target.value })}
                                    className="h-10 rounded-lg border border-line bg-surface px-3 text-ui outline-none focus:border-primary"
                                />
                                <select
                                    aria-label="Time"
                                    value={when.time}
                                    onChange={(event) => setWhen({ ...when, time: event.target.value })}
                                    className="h-10 rounded-lg border border-line bg-surface px-3 text-ui outline-none focus:border-primary"
                                >
                                    {times.map((time) => (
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
            </SettingRows>

            <SettingRows>
                <SettingRow
                    label="A/B test"
                    value={subjectTestValue(form.data.subject_test)}
                    problem={Boolean(subjectProblem)}
                    {...rows.row('subject')}
                >
                    <SubjectTestEditor
                        test={form.data.subject_test}
                        subject={email?.subject ?? ''}
                        people={people}
                        onChange={(test) => form.setData('subject_test', test)}
                    />
                    <Problem>{subjectProblem}</Problem>
                </SettingRow>
                <SettingRow
                    label="Warm-up"
                    value={`${paceNames[pace]}${ends ? `, ${ends}` : ''}`}
                    info={<PaceInfo paces={paces} />}
                    problem={Boolean(errors.pace)}
                    {...rows.row('pace')}
                >
                    {firstTime ? (
                        <>
                            <span className="text-ui font-semibold">Has {sender} sent newsletters before?</span>
                            <Tabs
                                fullWidth
                                options={{ moderate: 'No', aggressive: 'Yes' }}
                                value={pace === 'aggressive' ? 'aggressive' : 'moderate'}
                                onChange={(name) => form.setData('pace', { name, custom: null, for_sender: true })}
                            />
                            <span className="text-xs text-ink-muted">
                                {pace === 'aggressive'
                                    ? `Providers know it, so it starts with ${number(paces.aggressive.start)} emails a day for each.`
                                    : 'It starts small and grows every day, so providers learn to trust it.'}
                            </span>
                        </>
                    ) : (
                        <>
                            <PacePicker
                                paces={paces}
                                pace={
                                    form.data.pace ?? {
                                        name: pace,
                                        custom: estimate?.custom ?? null,
                                        for_sender: false,
                                    }
                                }
                                onChange={(pace) => form.setData('pace', pace)}
                            />
                            {form.data.pace && (
                                <ApplyTo
                                    sender={sender}
                                    others={estimate?.others ?? 0}
                                    pace={form.data.pace}
                                    onChange={(pace) => form.setData('pace', pace)}
                                />
                            )}
                        </>
                    )}
                    <Problem>{errors.pace}</Problem>
                </SettingRow>
                <SettingRow
                    label="Inactive people"
                    value={form.data.skip_unengaged ? 'Skipped' : 'Included'}
                    info={
                        <span>
                            People who got 5 or more campaigns in the last 6 months and opened or clicked none. Sending
                            to them makes inboxes trust you less.
                        </span>
                    }
                    {...rows.row('inactive')}
                >
                    <Tabs
                        fullWidth
                        options={{ skip: 'Skip them', include: 'Include them' }}
                        value={form.data.skip_unengaged ? 'skip' : 'include'}
                        onChange={(choice) => form.setData('skip_unengaged', choice === 'skip')}
                    />
                </SettingRow>
                {list?.archive_enabled && (
                    <SettingRow
                        label="Archive"
                        value={form.data.publish ? 'Published' : 'Not published'}
                        info={<span>Anyone can read it on the list’s archive page, without names.</span>}
                        {...rows.row('archive')}
                    >
                        <CheckboxField
                            label="Publish it in the archive when it starts"
                            checked={form.data.publish}
                            onChange={(event) => form.setData('publish', event.target.checked)}
                        />
                    </SettingRow>
                )}
                {inboxes.length > 0 && (
                    <SettingRow
                        label="Replies"
                        value={replyInbox?.name ?? 'To the From address'}
                        info={<span>Replies collected in an inbox show which campaign they answer.</span>}
                        problem={Boolean(errors.reply_inbox_id)}
                        {...rows.row('replies')}
                    >
                        <RadioCards
                            name="replies"
                            value={form.data.reply_inbox_id ?? ''}
                            onChange={(id) => form.setData('reply_inbox_id', id || null)}
                            options={[
                                ...inboxes.map((inbox) => ({ value: inbox.id, title: inbox.name })),
                                { value: '', title: `To ${form.data.from_address || 'the From address'}` },
                            ]}
                        />
                        <Problem>{errors.reply_inbox_id}</Problem>
                    </SettingRow>
                )}
                <SettingRow
                    label="Link tags"
                    value={linkTagsValue(form.data.link_tags)}
                    info={
                        <span>
                            UTM tags tell Google Analytics and similar tools that a visit came from this email. “Add”
                            keeps the ones already there.
                        </span>
                    }
                    problem={Boolean(errors.link_tags)}
                    {...rows.row('tags')}
                >
                    <LinkTagsEditor
                        tags={form.data.link_tags}
                        campaign={name}
                        onChange={(tags) => form.setData('link_tags', tags)}
                    />
                    <Problem>{errors.link_tags}</Problem>
                </SettingRow>
                <SettingRow label="Name" value={name} problem={Boolean(errors.name)} {...rows.row('name')}>
                    <Field
                        label="Only you see this"
                        placeholder={email?.template}
                        value={form.data.name}
                        maxLength={255}
                        onChange={(event) => form.setData('name', event.target.value)}
                        error={errors.name}
                    />
                </SettingRow>
            </SettingRows>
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
