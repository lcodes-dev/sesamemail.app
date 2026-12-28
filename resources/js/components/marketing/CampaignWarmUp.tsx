import { router, useForm, useHttp } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import PacePicker, { PaceInfo, paceNames } from '@/components/deliverability/PacePicker';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { TextareaField } from '@/components/ui/Field';
import Pill from '@/components/ui/Pill';
import SettingRow from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { day, number } from '@/lib/format';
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

    const ask = useEffectEvent(() => {
        http.transform(() => plan);
        http.post(`${base}/campaign-estimates`, { onSuccess: setEstimate, onError: () => setEstimate(null) }).catch(
            () => undefined,
        );
    });

    useEffect(() => {
        if (key === '') {
            return;
        }
        const timer = setTimeout(ask, 300);

        return () => clearTimeout(timer);
    }, [key]);

    return estimate;
}

/** "finishes about Dec 21", or nothing when it's over the same day. */
export function finish(estimate: Estimate | null) {
    if (!estimate) {
        return null;
    }
    if (!estimate.finishes_at) {
        return 'takes more than 4 months';
    }

    return estimate.days > 1 ? `finishes about ${day(estimate.finishes_at)}` : null;
}

export function ApplyTo({
    sender,
    others,
    pace,
    onChange,
}: {
    sender: string;
    others: number;
    pace: ChosenPace;
    onChange: (pace: ChosenPace) => void;
}) {
    if (pace.name === 'custom') {
        return (
            <span className="text-xs text-ink-muted">A custom warm-up applies to every campaign from {sender}.</span>
        );
    }

    return (
        <>
            <Tabs
                fullWidth
                options={{ campaign: 'This campaign', sender: `All from ${sender}` }}
                value={pace.for_sender ? 'sender' : 'campaign'}
                onChange={(choice) => onChange({ ...pace, for_sender: choice === 'sender' })}
            />
            <span className="text-xs text-ink-muted">
                {pace.for_sender
                    ? others > 0
                        ? `Changes ${others} other ${others === 1 ? 'campaign' : 'campaigns'} too.`
                        : 'Its next campaigns use it too.'
                    : 'Providers judge the sender, so a faster campaign is a risk for all of its mail.'}
            </span>
        </>
    );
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

/** How a waiting or sending campaign goes out: its warm-up, its speed, and who still waits at which provider. */
export default function SendingCard({
    campaign,
    delivery,
    paces,
    path,
    sendRate,
    placements,
    mailboxes,
}: {
    campaign: Campaign;
    delivery: Delivery | null;
    paces: Paces;
    path: string;
    sendRate: number | null;
    placements: Placement[];
    /** Where the workspace sent its tests before. */
    mailboxes: string[];
}) {
    const pace = campaign.pace ?? delivery?.sender_pace ?? 'moderate';
    const ends = finish(delivery);
    const started = campaign.started_at !== null;

    return (
        <Card title="Sending" flush>
            {delivery && (
                <SettingRow
                    label="Warm-up"
                    value={`${paceNames[pace]}${ends ? `, ${ends}` : ''}`}
                    info={<PaceInfo paces={paces} />}
                >
                    {(close) => (
                        <ChangePace campaign={campaign} delivery={delivery} paces={paces} path={path} onSaved={close} />
                    )}
                </SettingRow>
            )}
            <SettingRow label="Speed" value={`${campaign.rate} emails a second`}>
                {(close) => <Speed path={path} rate={campaign.rate} sendRate={sendRate} onSaved={close} />}
            </SettingRow>
            {campaign.list_id && <InboxTest path={path} placements={placements} mailboxes={mailboxes} />}
            {started && delivery && delivery.providers.length > 0 && (
                <table className="data-table">
                    <tbody>
                        {delivery.providers.map((row) => (
                            <tr key={row.provider}>
                                <td className="font-semibold">{label(row.provider)}</td>
                                <td className="text-right tabular-nums">{number(row.waiting)} waiting</td>
                                <td className="text-ui text-ink-muted">
                                    {row.paused ?? (
                                        <>
                                            {row.stage ? (
                                                <Pill tone="info">Recovering</Pill>
                                            ) : row.today >= row.limit ? (
                                                'More tomorrow'
                                            ) : null}
                                        </>
                                    )}
                                </td>
                                <td className="text-right">
                                    {row.paused && (
                                        <Button
                                            size="sm"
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
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}
        </Card>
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
        for_sender: delivery.sender_pace === null,
    });

    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(event) => {
                event.preventDefault();
                form.put(`${path}/pace`, { preserveScroll: true, onSuccess: onSaved });
            }}
        >
            <PacePicker paces={paces} pace={form.data} onChange={form.setData} />
            {delivery.sender_pace !== null && (
                <ApplyTo sender={delivery.sender} others={delivery.others} pace={form.data} onChange={form.setData} />
            )}
            {Object.values(form.errors).map((error) => (
                <span key={error} className="text-xs text-bad">
                    {error}
                </span>
            ))}
            <span>
                <Button disabled={form.processing}>Save</Button>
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
