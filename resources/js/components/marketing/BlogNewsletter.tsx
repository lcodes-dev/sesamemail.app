import { router, useForm, usePage } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Field, { CheckboxField, SelectField } from '@/components/ui/Field';
import Select from '@/components/ui/Select';
import SettingRow from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { dateTime } from '@/lib/format';
import type { Feed, FeedMode, Segment, SenderOption } from '@/types';

const modes: Record<FeedMode, string> = { weekly: 'Weekly', daily: 'Daily', each: 'Every post' };
const weekdays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const hours = Array.from({ length: 24 }, (_, hour) => `${String(hour).padStart(2, '0')}:00`);

function summary(feed: Feed) {
    const when = {
        weekly: `${weekdays[feed.weekday]}s at ${hours[feed.hour]}`,
        daily: `Every day at ${hours[feed.hour]}`,
        each: 'Every new post',
    }[feed.mode];

    return `${when}, ${feed.auto_send ? 'sent for you' : 'you send it'}`;
}

/** Turns new posts of a blog into campaigns to the list. */
export default function BlogNewsletter({
    feed,
    path,
    senders,
    segments,
}: {
    feed: Feed | null;
    path: string;
    senders: SenderOption[];
    segments: Segment[];
}) {
    return (
        <SettingRow
            label="From your blog"
            value={feed ? (feed.problem ?? summary(feed)) : 'Off'}
            problem={Boolean(feed?.problem)}
            info={
                <span>
                    Sesame reads your blog’s RSS feed and makes a campaign from what’s new, in your Markdown layout. It
                    waits for you to send it, unless you say otherwise.
                </span>
            }
        >
            {feed ? (
                <Settings key={feed.id} feed={feed} path={path} senders={senders} segments={segments} />
            ) : (
                <Connect path={path} />
            )}
        </SettingRow>
    );
}

function Connect({ path }: { path: string }) {
    const form = useForm({ url: '', time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone });

    return (
        <div className="flex items-start gap-2">
            <div className="flex-1">
                <Field
                    label="Blog or feed address"
                    type="url"
                    placeholder="https://acme.io/blog"
                    value={form.data.url}
                    onChange={(event) => form.setData('url', event.target.value)}
                    error={form.errors.url ?? form.errors.time_zone}
                />
            </div>
            <Button
                className="mt-[26px] h-10"
                disabled={form.processing || form.data.url === ''}
                onClick={() => form.post(`${path}/feed`, { preserveScroll: true })}
            >
                Connect
            </Button>
        </div>
    );
}

function Settings({
    feed,
    path,
    senders,
    segments,
}: {
    feed: Feed;
    path: string;
    senders: SenderOption[];
    segments: Segment[];
}) {
    const errors: Partial<Record<string, string>> = usePage().props.errors;
    const form = useForm({
        mode: feed.mode,
        weekday: feed.weekday,
        hour: feed.hour,
        from_address: feed.from_address,
        segment_id: feed.segment_id,
        auto_send: feed.auto_send,
    });
    const addresses = [
        ...new Set([
            feed.from_address,
            ...senders.filter((sender) => sender.verified).flatMap((sender) => sender.addresses),
        ]),
    ];

    return (
        <>
            <span className="truncate text-ui text-ink-muted">
                {feed.title} ·{' '}
                {feed.mode === 'each'
                    ? 'Checked every hour'
                    : `Next one ${dateTime(feed.next_at)}, if there’s anything new`}
            </span>
            <Tabs fullWidth options={modes} value={form.data.mode} onChange={(mode) => form.setData('mode', mode)} />
            {form.data.mode !== 'each' && (
                <div className="grid grid-cols-2 gap-2.5">
                    {form.data.mode === 'weekly' && (
                        <SelectField
                            label="Day"
                            value={form.data.weekday}
                            onChange={(event) => form.setData('weekday', Number(event.target.value))}
                        >
                            {weekdays.map((day, index) => (
                                <option key={day} value={index}>
                                    {day}
                                </option>
                            ))}
                        </SelectField>
                    )}
                    <SelectField
                        label="Time"
                        value={form.data.hour}
                        onChange={(event) => form.setData('hour', Number(event.target.value))}
                        hint={feed.time_zone}
                    >
                        {hours.map((hour, index) => (
                            <option key={hour} value={index}>
                                {hour}
                            </option>
                        ))}
                    </SelectField>
                </div>
            )}
            <Select
                label="From"
                options={addresses.map((address) => ({ value: address, label: address }))}
                value={form.data.from_address}
                onChange={(address) => form.setData('from_address', address)}
                error={form.errors.from_address}
            />
            {segments.length > 0 && (
                <Select
                    label="Send to"
                    options={[
                        { value: '', label: 'Everyone on the list' },
                        ...segments.map((segment) => ({ value: segment.id, label: segment.name })),
                    ]}
                    value={form.data.segment_id ?? ''}
                    onChange={(segment) => form.setData('segment_id', segment || null)}
                    error={form.errors.segment_id}
                />
            )}
            <CheckboxField
                label="Send without asking me"
                checked={form.data.auto_send}
                onChange={(event) => form.setData('auto_send', event.target.checked)}
            />
            {errors.feed && <span className="text-xs text-bad">{errors.feed}</span>}
            <div className="flex flex-wrap gap-2">
                <Button
                    onClick={() => form.put(`${path}/feed`, { preserveScroll: true })}
                    disabled={form.processing || !form.isDirty}
                >
                    Save
                </Button>
                <Button variant="secondary" onClick={() => router.post(`${path}/feed-drafts`)}>
                    Make a draft now
                </Button>
                <Button variant="danger" onClick={() => router.delete(`${path}/feed`, { preserveScroll: true })}>
                    Disconnect
                </Button>
            </div>
        </>
    );
}
