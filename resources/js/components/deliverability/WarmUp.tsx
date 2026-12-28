import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import type { DomainReadiness } from '@/components/deliverability/Readiness';
import PacePicker, { PaceInfo, paceNames } from '@/components/deliverability/PacePicker';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Dialog from '@/components/ui/Dialog';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import Pill, { type Tone } from '@/components/ui/Pill';
import RadioCards from '@/components/ui/RadioCards';
import SettingRow from '@/components/ui/SettingRow';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { ChosenPace, Pace, PaceName, Paces } from '@/types';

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
    campaigns: { id: string; name: string; status: string }[];
}

const stages: Record<Stage, string> = {
    probing: 'Blocked, trying a few a day',
    readers: 'Recovering: recent readers only',
    growing: 'Recovering: adding people',
};

function state(standing: Standing): { tone: Tone; text: string } {
    if (standing.stage) {
        return { tone: standing.stage === 'probing' ? 'bad' : 'info', text: stages[standing.stage] };
    }
    if (standing.health === 'likely_spam') {
        return { tone: 'bad', text: 'Probably going to spam' };
    }
    if (standing.health === 'possible_spam') {
        return { tone: 'warn', text: 'Fewer opens than usual' };
    }
    if (standing.slowed) {
        return { tone: 'warn', text: 'Slowed, it delays mail' };
    }
    if (standing.health === 'not_enough_data') {
        return { tone: 'neutral', text: 'Too little mail to tell' };
    }

    return { tone: 'ok', text: 'Fine' };
}

export default function WarmUp({
    senders,
    paces,
    readiness = [],
}: {
    senders: WarmUpSender[];
    paces: Paces;
    readiness?: DomainReadiness[];
}) {
    const { base } = useWorkspace();
    const [recovering, setRecovering] = useState<{ sender: WarmUpSender; standing: Standing } | null>(null);

    if (senders.length === 0) {
        return (
            <Card>
                <p className="m-0 text-ui text-ink-muted">
                    <Link href={`${base}/identities`}>Verify a sender</Link> to see how fast its campaigns may grow.
                </p>
            </Card>
        );
    }

    return (
        <div className="flex flex-col gap-3">
            {senders.map((sender) => (
                <Card key={sender.id} title={sender.name} flush>
                    <SettingRow
                        label="Warm-up"
                        value={sender.pace ? paceNames[sender.pace] : 'Moderate, asked on its first campaign'}
                        info={<PaceInfo paces={paces} />}
                    >
                        {(close) => <SenderPace sender={sender} paces={paces} onSaved={close} />}
                    </SettingRow>
                    {sender.campaigns.length > 0 && (
                        <SettingRow
                            label="Used by"
                            value={sender.campaigns.map((campaign, index) => (
                                <span key={campaign.id}>
                                    {index > 0 && ', '}
                                    <Link href={`${base}/campaigns/${campaign.id}`}>{campaign.name}</Link>
                                </span>
                            ))}
                        />
                    )}
                    {sender.providers.length > 0 && (
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Provider</th>
                                    <th className="text-right">Campaign emails today</th>
                                    <th>State</th>
                                    <th className="w-12" />
                                </tr>
                            </thead>
                            <tbody>
                                {sender.providers.map((standing) => {
                                    const { tone, text } = state(standing);

                                    return (
                                        <tr key={standing.provider}>
                                            <td className="font-semibold">{label(standing.provider)}</td>
                                            <td className="text-right whitespace-nowrap tabular-nums">
                                                {number(standing.today)}{' '}
                                                <span className="text-ink-muted">of {number(standing.limit)}</span>
                                            </td>
                                            <td title={standing.reason ?? undefined}>
                                                <Pill tone={tone}>{text}</Pill>
                                            </td>
                                            <td className="text-right">
                                                <Menu
                                                    label={`More for ${label(standing.provider)}`}
                                                    items={[
                                                        standing.stage
                                                            ? {
                                                                  label: 'End recovery',
                                                                  onSelect: () =>
                                                                      router.delete(
                                                                          `${base}/deliverability/senders/${sender.id}/recoveries/${standing.provider}`,
                                                                          { preserveScroll: true },
                                                                      ),
                                                              }
                                                            : {
                                                                  label: 'Start recovery',
                                                                  onSelect: () => setRecovering({ sender, standing }),
                                                              },
                                                    ]}
                                                />
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    )}
                </Card>
            ))}
            {recovering && (
                <StartRecovery
                    {...recovering}
                    problems={
                        readiness
                            .find((domain) => domain.id === recovering.sender.id)
                            ?.checks.filter((check) => check.state !== 'ok') ?? []
                    }
                    onClose={() => setRecovering(null)}
                />
            )}
        </div>
    );
}

function SenderPace({ sender, paces, onSaved }: { sender: WarmUpSender; paces: Paces; onSaved: () => void }) {
    const { base } = useWorkspace();
    const form = useForm<ChosenPace>({ name: sender.pace ?? 'moderate', custom: sender.custom, for_sender: true });

    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(event) => {
                event.preventDefault();
                form.put(`${base}/deliverability/senders/${sender.id}/pace`, {
                    preserveScroll: true,
                    onSuccess: onSaved,
                });
            }}
        >
            <PacePicker paces={paces} pace={form.data} onChange={form.setData} />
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

function StartRecovery({
    sender,
    standing,
    problems,
    onClose,
}: {
    sender: WarmUpSender;
    standing: Standing;
    problems: DomainReadiness['checks'];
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
                            {check.name}. {check.text}.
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
