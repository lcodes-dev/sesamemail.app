import { router, useForm, useHttp } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import PacePicker from '@/components/deliverability/PacePicker';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { TextareaField } from '@/components/ui/Field';
import ProgressBar from '@/components/ui/ProgressBar';
import SettingRow from '@/components/ui/SettingRow';
import { dateTime, day, number, people as peopleOf, plural } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { Campaign, ChosenPace, Estimate, Pace, PaceName, Paces } from '@/types';

export interface PlannedDelivery extends Estimate {
    pace: PaceName | null;
    custom: Pace | null;
    others: number;
}

/** Asks when a campaign would reach everyone, each time its people, start or pace change. */
export function useEstimate(plan: {
    from_address: string;
    people: Record<string, number> | null;
    starts_at: string | null;
    pace: ChosenPace | null;
}) {
    const { base } = useWorkspace();
    const http = useHttp<Record<string, never>, PlannedDelivery>({});
    const [estimate, setEstimate] = useState<PlannedDelivery | null>(null);
    const key = plan.people && plan.from_address ? JSON.stringify(plan) : '';

    const [answered, setAnswered] = useState('');

    const ask = useEffectEvent(() => {
        http.transform(() => plan);
        http.post(`${base}/campaign-estimates`, {
            onSuccess: setEstimate,
            onError: () => setEstimate(null),
            onFinish: () => setAnswered(key),
        }).catch(() => undefined);
    });

    useEffect(() => {
        if (key === '') {
            return;
        }
        const timer = setTimeout(ask, 300);

        return () => clearTimeout(timer);
    }, [key]);

    return { estimate, waiting: key !== answered };
}

/** "Goes out over 7 days, done about Jan 4". */
export function goesOut(estimate: Estimate) {
    if (!estimate.finishes_at) {
        return 'Takes more than 4 months';
    }

    return estimate.days > 1
        ? `Goes out over ${estimate.days} days, done about ${day(estimate.finishes_at)}`
        : 'Goes out the same day';
}

export interface Delivery extends Estimate {
    sender: string;
    sender_pace: PaceName | null;
    custom: Pace | null;
    others: number;
    providers: {
        provider: string;
        waiting: number;
        today: number;
        limit: number;
        paused: string | null;
        stage: string | null;
    }[];
}

/** How far a campaign is, and what holds it up. */
export function ProgressCard({
    campaign,
    delivery,
    paces,
    path,
}: {
    campaign: Campaign;
    delivery: Delivery | null;
    paces: Paces;
    path: string;
}) {
    const [changing, setChanging] = useState(false);
    const started = campaign.started_at !== null;
    const done = campaign.sent + campaign.failed;
    const people = delivery?.reached.reduce((sum, { people }) => sum + people, 0) ?? 0;
    const slow = delivery !== null && (delivery.days > 1 || !delivery.finishes_at);
    const ends =
        delivery && slow && campaign.status !== 'paused'
            ? delivery.finishes_at
                ? `, done about ${day(delivery.finishes_at)}`
                : ', which takes more than 4 months'
            : '';
    const held = started
        ? (delivery?.providers ?? []).filter(
              (row) => row.paused || row.stage || row.waiting > Math.max(0, row.limit - row.today),
          )
        : [];
    const change = delivery && (slow || held.length > 0) && (
        <Button variant="secondary" aria-expanded={changing} onClick={() => setChanging(!changing)}>
            Change warm-up
        </Button>
    );

    return (
        <Card flush>
            <div className="flex flex-col gap-3 px-3.5 py-3.5">
                <div className="flex flex-wrap items-center gap-3">
                    <h2 className="m-0 flex-1 text-[15px]">
                        {started
                            ? `${number(done)} of ${number(campaign.total)} sent${ends}.`
                            : `Goes to ${peopleOf(people)}${campaign.scheduled_at ? ` ${dateTime(campaign.scheduled_at)}` : ' when you send it'}${ends}.`}
                    </h2>
                    {held.length === 0 && change}
                </div>
                {started && (
                    <ProgressBar
                        percent={campaign.total > 0 ? (done / campaign.total) * 100 : 100}
                        striped={campaign.status === 'sending'}
                    />
                )}
            </div>
            {held.map((row, index) => (
                <div
                    key={row.provider}
                    className="flex flex-wrap items-center gap-3 border-t border-divider px-3.5 py-2.5 text-ui"
                >
                    <span className="min-w-0 flex-1">
                        <b className="font-semibold">{label(row.provider)}:</b>{' '}
                        {row.paused
                            ? `${number(row.waiting)} wait. ${row.paused}`
                            : row.stage
                              ? `${number(row.waiting)} wait while we win it back.`
                              : row.today === 0
                                ? `${number(row.waiting)} wait, today’s limit is ${number(row.limit)}.`
                                : row.today >= row.limit
                                  ? `${number(row.waiting)} wait until tomorrow, today’s ${number(row.limit)} are sent.`
                                  : `${number(row.waiting)} wait, ${number(row.limit - row.today)} more can go today.`}
                    </span>
                    {row.paused && (
                        <Button
                            variant="secondary"
                            onClick={() =>
                                router.post(
                                    `${path}/provider-resumes`,
                                    { provider: row.provider },
                                    { preserveScroll: true },
                                )
                            }
                        >
                            Send anyway
                        </Button>
                    )}
                    {index === 0 && change}
                </div>
            ))}
            {changing && delivery && (
                <div className="flex max-w-[480px] flex-col gap-3 border-t border-divider px-3.5 py-3.5">
                    <ChangePace
                        campaign={campaign}
                        delivery={delivery}
                        paces={paces}
                        path={path}
                        onSaved={() => setChanging(false)}
                    />
                </div>
            )}
        </Card>
    );
}

/** The parts of sending that rarely need a look. */
export function SendingRows({
    campaign,
    path,
    sendRate,
    placements,
    mailboxes,
}: {
    campaign: Campaign;
    path: string;
    sendRate: number | null;
    placements: Placement[];
    /** Where the workspace sent its tests before. */
    mailboxes: string[];
}) {
    return (
        <>
            <SettingRow label="Speed" value={`${plural(campaign.rate, 'email')} a second`}>
                {(close) => <Speed path={path} rate={campaign.rate} sendRate={sendRate} onSaved={close} />}
            </SettingRow>
            {campaign.list_id && <InboxTest path={path} placements={placements} mailboxes={mailboxes} />}
        </>
    );
}

export interface Placement {
    id: string;
    email: string;
    provider: string;
    landed: string | null;
}

const folders = { inbox: 'Inbox', promotions: 'Promotions', spam: 'Spam', missing: 'Nowhere' };

function InboxTest({ path, placements, mailboxes }: { path: string; placements: Placement[]; mailboxes: string[] }) {
    const form = useForm({ emails: mailboxes.join('\n') });
    const seen = placements.filter((test) => test.landed);
    const fine = seen.filter((test) => test.landed === 'inbox' || test.landed === 'promotions');
    const problem = Object.values(form.errors)[0];

    return (
        <SettingRow
            label="Inbox test"
            value={
                placements.length === 0
                    ? 'Not tried'
                    : seen.length === 0
                      ? 'Where did it land?'
                      : `${fine.length} of ${seen.length} in the inbox`
            }
            problem={seen.length > fine.length}
            info={
                <span>
                    Send this email to a few mailboxes of your own, at Gmail, Outlook and others, and note the folder it
                    lands in. Tests don’t count in the campaign’s numbers.
                </span>
            }
        >
            {placements.map((test) => (
                <label key={test.id} className="flex items-center gap-3 text-ui">
                    <span className="min-w-0 flex-1 truncate">{test.email}</span>
                    <select
                        aria-label={`Where ${test.email} got it`}
                        value={test.landed ?? ''}
                        onChange={(event) =>
                            router.put(
                                `${path}/placements/${test.id}`,
                                { landed: event.target.value },
                                { preserveScroll: true },
                            )
                        }
                        className="h-8 cursor-pointer rounded-control border border-line bg-surface px-2 font-semibold"
                    >
                        <option value="" disabled>
                            It landed in…
                        </option>
                        {Object.entries(folders).map(([value, name]) => (
                            <option key={value} value={value}>
                                {name}
                            </option>
                        ))}
                    </select>
                </label>
            ))}
            <TextareaField
                label="Your own mailboxes, one per line"
                rows={3}
                value={form.data.emails}
                onChange={(event) => form.setData('emails', event.target.value)}
                error={problem}
            />
            <span>
                <Button
                    variant="secondary"
                    disabled={form.processing || form.data.emails.trim() === ''}
                    onClick={() => {
                        form.transform(({ emails }) => ({ emails: emails.split(/[\s,]+/).filter(Boolean) }));
                        form.post(`${path}/placements`, { preserveScroll: true });
                    }}
                >
                    {placements.length > 0 ? 'Send again' : 'Send the test'}
                </Button>
            </span>
        </SettingRow>
    );
}

function ChangePace({
    campaign,
    delivery,
    paces,
    path,
    onSaved,
}: {
    campaign: Campaign;
    delivery: Delivery;
    paces: Paces;
    path: string;
    onSaved: () => void;
}) {
    const form = useForm<ChosenPace>({
        name: campaign.pace ?? delivery.sender_pace ?? 'moderate',
        custom: delivery.custom,
        for_sender: campaign.pace === null,
    });
    const { estimate } = useEstimate({
        from_address: campaign.from_address,
        people: Object.fromEntries(delivery.reached.map(({ provider, people }) => [provider, people])),
        starts_at: campaign.scheduled_at,
        pace: form.data,
    });

    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(event) => {
                event.preventDefault();
                form.put(`${path}/pace`, { preserveScroll: true, onSuccess: onSaved });
            }}
        >
            <PacePicker
                paces={paces}
                pace={form.data}
                sender={delivery.sender}
                reached={(estimate ?? delivery).reached}
                canDiffer={delivery.sender_pace !== null}
                onChange={form.setData}
            />
            {Object.values(form.errors).map((error) => (
                <span key={error} className="text-xs text-bad">
                    {error}
                </span>
            ))}
            <span>
                <Button type="submit" disabled={form.processing}>
                    Save
                </Button>
            </span>
        </form>
    );
}

function Speed({
    path,
    rate,
    sendRate,
    onSaved,
}: {
    path: string;
    rate: number;
    sendRate: number | null;
    onSaved: () => void;
}) {
    const form = useForm({ rate });

    return (
        <>
            <label className="flex flex-col gap-2 text-ui">
                <span>
                    <b className="tabular-nums">{form.data.rate}</b> emails a second
                    {sendRate !== null && (
                        <span className="text-ink-muted">
                            {' '}
                            · leaves {Math.max(0, sendRate - form.data.rate).toFixed(1)} a second for account email
                        </span>
                    )}
                </span>
                <input
                    type="range"
                    min={1}
                    max={Math.max(1, Math.floor(sendRate ?? 50))}
                    step={1}
                    value={form.data.rate}
                    onChange={(event) => form.setData('rate', Number(event.target.value))}
                />
                {form.errors.rate && <span className="text-xs text-bad">{form.errors.rate}</span>}
            </label>
            <span>
                <Button
                    onClick={() => form.put(path, { preserveScroll: true, onSuccess: onSaved })}
                    disabled={form.processing || form.data.rate === rate}
                >
                    Save
                </Button>
            </span>
        </>
    );
}
