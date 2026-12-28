import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import PacePicker, { paceNames } from '@/components/deliverability/PacePicker';
import Button, { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Dialog from '@/components/ui/Dialog';
import Icon from '@/components/ui/Icon';
import Notice from '@/components/ui/Notice';
import Pill, { type Tone } from '@/components/ui/Pill';
import RadioCards from '@/components/ui/RadioCards';
import SettingRow from '@/components/ui/SettingRow';
import { day } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { ChosenPace, Pace, PaceName, Paces } from '@/types';

export interface DomainCheck {
    name: string;
    state: 'ok' | 'warn' | 'bad' | 'tip';
    text: string;
    /** What the button that helps says, or "" when there is none. */
    fix: string;
}

export interface DomainReadiness {
    id: string;
    name: string;
    checks: DomainCheck[];
}

type Stage = 'probing' | 'readers' | 'growing';

export interface Standing {
    provider: string;
    today: number;
    limit: number;
    usual: number;
    health: 'healthy' | 'possible_spam' | 'likely_spam' | 'blocked' | 'not_enough_data';
    reason: string | null;
    since: string | null;
    stage: Stage | null;
    slowed: boolean;
}

export interface WarmUpSender {
    id: string;
    name: string;
    pace: PaceName | null;
    custom: Pace | null;
    providers: Standing[];
    /** The campaign its warm-up spreads over several days. */
    progress: { campaign_id: string; day: number; days: number; finishes_at: string | null } | null;
}

const stages: Record<Stage, string> = {
    probing: 'Blocked, trying a few a day',
    readers: 'Recovering, recent readers only',
    growing: 'Recovering, adding people',
};

const slowed = 'Slowed down';

export function stateOf(standing: Standing): { tone: Tone; text: string } {
    if (standing.stage) {
        return { tone: standing.stage === 'probing' ? 'bad' : 'info', text: stages[standing.stage] };
    }
    if (standing.health === 'blocked') {
        return { tone: 'bad', text: 'Blocked' };
    }
    if (standing.health === 'likely_spam') {
        return { tone: 'bad', text: 'Probably going to spam' };
    }
    if (standing.health === 'possible_spam') {
        return { tone: 'warn', text: 'Fewer opens than usual' };
    }
    if (standing.slowed) {
        return { tone: 'warn', text: slowed };
    }
    if (standing.health === 'not_enough_data') {
        return { tone: 'neutral', text: 'Too little email to tell' };
    }

    return { tone: 'ok', text: 'Healthy' };
}

const row = 'flex min-h-11 flex-wrap items-center gap-3 border-b border-divider px-3.5 py-2 text-ui last:border-b-0';

/** What each sender still needs, how its warm-up goes, and the providers that don't take its email well. */
export default function Domains({
    senders,
    readiness,
    paces,
    onReports,
}: {
    senders: WarmUpSender[];
    readiness?: DomainReadiness[];
    paces: Paces;
    /** Opens the DMARC reports further down. */
    onReports: () => void;
}) {
    const { base, locked } = useWorkspace();
    const [recovering, setRecovering] = useState<{ sender: WarmUpSender; standing: Standing } | null>(null);
    const campaigns = !locked.includes('marketing');
    const checksOf = (id: string) => readiness?.find((domain) => domain.id === id)?.checks ?? [];

    if (senders.length === 0) {
        return (
            <Card>
                <div className="flex flex-wrap items-center gap-3 text-ui">
                    <span className="flex-1">
                        Add a domain to send from, and this page tells you if inboxes trust it.
                    </span>
                    <ButtonLink href={`${base}/identities`}>Add a domain</ButtonLink>
                </div>
            </Card>
        );
    }

    return (
        <>
            {senders.map((sender) => {
                const checks = checksOf(sender.id);
                const problems = checks.filter((check) => check.state === 'bad' || check.state === 'warn');
                const troubled = sender.providers.filter(
                    (standing) => !['ok', 'neutral'].includes(stateOf(standing).tone),
                );
                // A provider we already slow down for, or win back, needs nothing from anybody.
                const handled = troubled.filter((standing) => standing.stage || stateOf(standing).text === slowed);
                const wrong = problems.length + troubled.length - handled.length;
                const bad =
                    problems.some((check) => check.state === 'bad') ||
                    troubled.some((standing) => !standing.stage && stateOf(standing).tone === 'bad');

                return (
                    <Card
                        key={sender.id}
                        title={sender.name}
                        actions={
                            !readiness ? (
                                <Pill tone="neutral">Checking</Pill>
                            ) : wrong === 0 ? (
                                <Pill tone={handled.length > 0 ? 'info' : 'ok'}>
                                    {handled.length > 0 ? 'Recovering' : 'All good'}
                                </Pill>
                            ) : (
                                <Pill tone={bad ? 'bad' : 'warn'}>
                                    {wrong} {wrong === 1 ? 'thing' : 'things'} to fix
                                </Pill>
                            )
                        }
                        flush
                    >
                        {problems.map((check, index) => (
                            <div key={check.name} className={row}>
                                <span className="min-w-0 flex-1">{check.text}</span>
                                {check.fix &&
                                    (check.name === 'DMARC' && check.state === 'warn' ? (
                                        <Button variant={index === 0 ? 'primary' : 'secondary'} onClick={onReports}>
                                            {check.fix}
                                        </Button>
                                    ) : (
                                        <ButtonLink
                                            variant={index === 0 ? 'primary' : 'secondary'}
                                            href={`${base}/identities/${sender.id}`}
                                        >
                                            {check.fix}
                                        </ButtonLink>
                                    ))}
                            </div>
                        ))}
                        {troubled.map((standing) => (
                            <div key={standing.provider} className={row}>
                                <span className="min-w-0 flex-1">
                                    <b className="font-semibold">{label(standing.provider)}:</b>{' '}
                                    {stateOf(standing).text}.{' '}
                                    <span className="text-ink-muted">
                                        {stateOf(standing).text === slowed
                                            ? 'It delays your email, so we send it less at a time until it stops.'
                                            : standing.reason}
                                    </span>
                                </span>
                                {standing.stage ? (
                                    <Button
                                        variant="secondary"
                                        onClick={() =>
                                            router.delete(
                                                `${base}/deliverability/senders/${sender.id}/recoveries/${standing.provider}`,
                                                { preserveScroll: true },
                                            )
                                        }
                                    >
                                        End recovery
                                    </Button>
                                ) : (
                                    campaigns &&
                                    stateOf(standing).text !== slowed && (
                                        <Button
                                            variant={problems.length === 0 ? 'primary' : 'secondary'}
                                            onClick={() => setRecovering({ sender, standing })}
                                        >
                                            Win back {label(standing.provider)}
                                        </Button>
                                    )
                                )}
                            </div>
                        ))}
                        {sender.progress ? (
                            <Link
                                href={`${base}/campaigns/${sender.progress.campaign_id}`}
                                className={`${row} text-ink no-underline hover:bg-fill hover:no-underline`}
                            >
                                <span className="flex-1">
                                    Warm-up: day {sender.progress.day} of {sender.progress.days}
                                    {sender.progress.finishes_at && `, done about ${day(sender.progress.finishes_at)}`}
                                </span>
                                <Icon name="chevron-right" className="size-4 flex-none text-ink-muted" />
                            </Link>
                        ) : (
                            campaigns &&
                            sender.pace && (
                                <SettingRow label="Warm-up" value={paceNames[sender.pace]}>
                                    {(close) => <SenderPace sender={sender} paces={paces} onSaved={close} />}
                                </SettingRow>
                            )
                        )}
                        {checks
                            .filter((check) => check.state === 'tip')
                            .map((check) => (
                                <div key={check.name} className={`${row} text-ink-muted`}>
                                    {check.text}
                                </div>
                            ))}
                    </Card>
                );
            })}
            {recovering && (
                <StartRecovery
                    {...recovering}
                    problems={checksOf(recovering.sender.id).filter((check) => ['bad', 'warn'].includes(check.state))}
                    onClose={() => setRecovering(null)}
                />
            )}
        </>
    );
}

function SenderPace({ sender, paces, onSaved }: { sender: WarmUpSender; paces: Paces; onSaved: () => void }) {
    const { base } = useWorkspace();
    const form = useForm<ChosenPace>({ name: sender.pace ?? 'moderate', custom: sender.custom, for_sender: true });

    return (
        <form
            className="flex max-w-[448px] flex-col gap-3"
            onSubmit={(event) => {
                event.preventDefault();
                form.put(`${base}/deliverability/senders/${sender.id}/pace`, {
                    preserveScroll: true,
                    onSuccess: onSaved,
                });
            }}
        >
            <PacePicker paces={paces} pace={form.data} sender={sender.name} onChange={form.setData} />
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

function StartRecovery({
    sender,
    standing,
    problems,
    onClose,
}: {
    sender: WarmUpSender;
    standing: Standing;
    problems: DomainCheck[];
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useForm({ provider: standing.provider, skip_held: false });
    const provider = label(standing.provider);

    return (
        <Dialog
            title={`Win back ${provider}`}
            lead={`Campaigns from ${sender.name} go first to people at ${provider} who opened or clicked in the last month. After 3 good days Sesame adds more, until everyone gets them again. It usually takes 2 to 4 weeks.`}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Not now
                    </Button>
                    <Button
                        disabled={form.processing}
                        onClick={() =>
                            form.post(`${base}/deliverability/senders/${sender.id}/recoveries`, {
                                preserveScroll: true,
                                onSuccess: onClose,
                            })
                        }
                    >
                        Start recovery
                    </Button>
                </>
            }
        >
            {(standing.reason || problems.length > 0) && (
                <Notice tone="warn">
                    {standing.reason && <span className="block">{standing.reason}</span>}
                    {problems.length > 0 && <b className="block font-semibold">Fix first, or it comes back:</b>}
                    {problems.map((check) => (
                        <span key={check.name} className="block">
                            {check.text}
                        </span>
                    ))}
                </Notice>
            )}
            <RadioCards
                name="skip_held"
                value={form.data.skip_held ? 'skip' : 'later'}
                onChange={(choice) => form.setData('skip_held', choice === 'skip')}
                options={[
                    { value: 'later', title: 'Everyone else gets campaigns later' },
                    { value: 'skip', title: 'Everyone else skips them', description: 'For news that gets old' },
                ]}
            />
        </Dialog>
    );
}
