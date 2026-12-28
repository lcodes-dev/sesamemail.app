import { Link, router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import AutomationSettings, { TriggerEditor, type AutomationChanges } from '@/components/automations/AutomationSettings';
import { all, change, entrySummary, triggerSummary } from '@/components/automations/flow';
import Flow, { FlowCard } from '@/components/automations/FlowSteps';
import People from '@/components/automations/People';
import WriteEmail from '@/components/marketing/WriteEmail';
import Button from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import Pill from '@/components/ui/Pill';
import SettingRow, { SettingRows } from '@/components/ui/SettingRow';
import AppLayout from '@/layouts/AppLayout';
import { day, number, people as peopleOf } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type {
    ApprovedEmail,
    Automation,
    AutomationStep,
    AutomationToDo,
    ContactList,
    Enrollment,
    FilterOptions,
    SenderOption,
    StepCount,
} from '@/types';

interface Props {
    automation: Automation;
    version: { number: number } | null;
    /** The draft differs from what people go through now. */
    changed: boolean;
    todos: AutomationToDo[];
    /** Since when it's on, and how many people it took in. */
    started: { on: string | null; people: number };
    running: number;
    counts: StepCount[];
    people: { data: Enrollment[] };
    emails: ApprovedEmail[];
    lists: ContactList[];
    endpoints: { id: string; url: string; description: string | null }[];
    senders: SenderOption[];
    filter_options: FilterOptions;
}

export default function Show(props: Props) {
    const { automation, version, changed, todos, started, running, counts, people, emails } = props;
    const { lists, endpoints, senders, filter_options } = props;
    const { base } = useWorkspace();
    const errors: Partial<Record<string, string>> = usePage().props.errors;
    const [view, setView] = useState<'steps' | 'people'>('steps');
    const [open, setOpen] = useState<string | null>(null);
    const [writing, setWriting] = useState<string | null>(null);
    const [dialog, setDialog] = useState<'publish' | 'delete' | null>(null);
    const [saving, setSaving] = useState(false);
    const path = `${base}/automations/${automation.id}`;
    const { draft } = automation;
    const list = lists.find(({ id }) => id === automation.list_id) ?? null;
    const isOn = automation.status === 'active';
    const written = all(draft.steps).find(({ id }) => id === writing);
    const senderTodo = todos.find(({ where }) => where === 'from');

    const save = (changes: AutomationChanges, done?: () => void) => {
        const { name, kind, list_id, from_address } = automation;
        router.put(
            path,
            { name, kind, list_id, from_address: from_address || null, draft, ...changes } as unknown as Record<
                string,
                string
            >,
            {
                preserveScroll: true,
                onStart: () => setSaving(true),
                onFinish: () => setSaving(false),
                onSuccess: () => done?.(),
            },
        );
    };
    const publish = () =>
        router.post(
            `${path}/versions`,
            {},
            {
                preserveScroll: true,
                onStart: () => setSaving(true),
                onFinish: () => {
                    setSaving(false);
                    setDialog(null);
                },
            },
        );
    const turnOn = () => router.delete(`${path}/pause`, { preserveScroll: true });
    const turnOff = () => router.post(`${path}/pause`, {}, { preserveScroll: true });

    /** Opens the first thing that's left to do, where it is. */
    const goToFirst = () => {
        const [{ where }] = todos;
        const step = all(draft.steps).find(({ id }) => id === where);
        setView('steps');
        if (step?.type === 'send') {
            setWriting(step.id);
        } else {
            setOpen(where);
        }
        requestAnimationFrame(() =>
            document.getElementById(`step-${where}`)?.scrollIntoView({ block: 'center', behavior: 'smooth' }),
        );
    };

    const main = () => {
        if (changed && todos.length > 0) {
            return (
                <Button className="max-md:w-full" onClick={goToFirst}>
                    {todos.length === 1 ? '1 thing left' : `${todos.length} things left`}
                </Button>
            );
        }
        if (changed) {
            return (
                <Button
                    className="max-md:w-full"
                    disabled={saving}
                    onClick={() => (version && running > 0 ? setDialog('publish') : publish())}
                >
                    {version ? 'Publish changes' : 'Turn on'}
                </Button>
            );
        }

        return isOn ? (
            <Button variant="secondary" className="max-md:w-full" onClick={turnOff}>
                Turn off
            </Button>
        ) : (
            <Button className="max-md:w-full" onClick={turnOn}>
                Turn on
            </Button>
        );
    };

    return (
        <AppLayout title={automation.name} parent={{ label: 'Automations', href: `${base}/automations` }}>
            <div className="mb-3.5 flex items-center gap-2.5 bg-page max-md:sticky max-md:top-14 max-md:z-20 max-md:-mx-4 max-md:border-b max-md:border-line max-md:px-4 max-md:py-2">
                <h1 className="m-0 min-w-0 max-md:text-lg">
                    <Name key={automation.name} name={automation.name} onSave={(name) => save({ name })} />
                </h1>
                {isOn && automation.problem ? (
                    <Pill tone="bad">Waiting</Pill>
                ) : (
                    <Pill tone={isOn ? 'ok' : 'neutral'}>{isOn ? 'On' : 'Off'}</Pill>
                )}
                <span className="ml-auto flex flex-none items-center gap-2">
                    <Menu
                        label="More for this automation"
                        items={[
                            ...(isOn && changed ? [{ label: 'Turn off', onSelect: turnOff }] : []),
                            ...(automation.status === 'paused' && changed
                                ? [{ label: 'Turn on without the changes', onSelect: turnOn }]
                                : []),
                            { label: 'Delete', danger: true, onSelect: () => setDialog('delete') },
                        ]}
                    />
                    <span className="max-md:hidden">{main()}</span>
                </span>
            </div>
            <div className="fixed inset-x-0 bottom-0 z-20 border-t border-line bg-page p-3 md:hidden">{main()}</div>

            {(errors.automation || errors.name || (isOn && automation.problem)) && (
                <div className="mx-auto mb-3 flex max-w-[560px] flex-col gap-3">
                    {isOn && automation.problem && (
                        <Notice tone="bad" icon="info">
                            Emails wait: {automation.problem} They go out once it’s fixed.
                        </Notice>
                    )}
                    {(errors.automation ?? errors.name) && (
                        <Notice tone="bad">{errors.automation ?? errors.name}</Notice>
                    )}
                </div>
            )}

            {view === 'people' ? (
                <div className="flex flex-col gap-3">
                    <button type="button" className={textLink} onClick={() => setView('steps')}>
                        Back to the steps
                    </button>
                    <People people={people} steps={draft.steps} path={path} contacts={`${base}/contacts`} />
                </div>
            ) : (
                <div className="mx-auto max-w-[560px] max-md:pb-20">
                    <p className="mt-0 mb-4 text-center text-ui text-ink-muted">
                        {version && started.on ? (
                            <>
                                {isOn ? 'On since' : 'First on'} {day(started.on)}. {number(started.people)}{' '}
                                {started.people === 1 ? 'person has' : 'people have'}{' '}
                                {draft.trigger.type === 'joined' ? 'joined' : 'started it'} since.{' '}
                                {started.people > 0 && (
                                    <button type="button" className={textLink} onClick={() => setView('people')}>
                                        See who
                                    </button>
                                )}
                            </>
                        ) : (
                            whoGetsIt(automation, list)
                        )}
                    </p>
                    <FlowCard
                        id="trigger"
                        icon={draft.trigger.type === 'joined' ? 'user-plus' : 'events'}
                        title={starts(automation, list)}
                        detail={startsFor(automation, list)}
                        todo={todos.find(({ where }) => where === 'trigger')?.text}
                        aside={
                            version && started.people > 0
                                ? `${number(started.people)} ${draft.trigger.type === 'joined' ? 'joined' : 'started'}`
                                : ''
                        }
                        open={open === 'trigger'}
                        onPress={() => setOpen(open === 'trigger' ? null : 'trigger')}
                    >
                        {open === 'trigger' && (
                            <TriggerEditor
                                automation={automation}
                                lists={lists}
                                senders={senders}
                                known={filter_options.events}
                                saving={saving}
                                error={errors.list_id}
                                onSave={(changes) => save(changes, () => setOpen(null))}
                                onCancel={() => setOpen(null)}
                            />
                        )}
                    </FlowCard>
                    <Flow
                        steps={draft.steps}
                        counts={version ? counts : null}
                        todos={todos}
                        options={{
                            emails,
                            lists,
                            endpoints,
                            filters: filter_options,
                            timeZone: draft.time_zone,
                            hasList: automation.kind === 'marketing',
                            developers: `${base}/developers`,
                        }}
                        saving={saving}
                        open={open}
                        onOpen={setOpen}
                        onWrite={(step) => setWriting(step.id)}
                        onChange={(steps, done) => save({ draft: { ...draft, steps } }, done)}
                    />
                    <div id="step-from" className="mt-6 flex scroll-mt-32 flex-col gap-3">
                        {senderTodo && automation.from_address && (
                            <Notice tone="info">
                                {senderTodo.text}{' '}
                                <Link href={`${base}/deliverability`} className="font-semibold text-ink">
                                    Open Deliverability
                                </Link>
                            </Notice>
                        )}
                        <SettingRows>
                            <SettingRow
                                key={open === 'from' ? 'asked' : 'settings'}
                                label={
                                    automation.from_address
                                        ? `From ${automation.from_address}, ${entrySummary(draft)}`
                                        : 'Pick who it’s from'
                                }
                                group
                                startOpen={open === 'from'}
                            >
                                <AutomationSettings
                                    key={`${automation.kind}-${automation.list_id ?? ''}`}
                                    automation={automation}
                                    lists={lists}
                                    senders={senders}
                                    filters={filter_options}
                                    saving={saving}
                                    errors={errors}
                                    first={open === 'from' ? 'from' : null}
                                    onSave={save}
                                />
                            </SettingRow>
                        </SettingRows>
                    </div>
                </div>
            )}

            {written && (
                <WriteEmail
                    name={written.name}
                    kind={automation.kind === 'marketing' ? 'marketing' : 'transactional'}
                    from={automation.from_address}
                    list={automation.list_id}
                    editing={written.template_version_id}
                    templates={emails}
                    onUse={(version) =>
                        save({ draft: { ...draft, steps: use(draft.steps, written, version) } }, () => setWriting(null))
                    }
                    onClose={() => setWriting(null)}
                />
            )}
            {dialog === 'publish' && (
                <Dialog
                    title="Publish changes?"
                    lead={`${number(running)} ${running === 1 ? 'person finishes' : 'people finish'} the version they started. Everyone after them gets this one.`}
                    onClose={() => setDialog(null)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setDialog(null)}>
                                Cancel
                            </Button>
                            <Button disabled={saving} onClick={publish}>
                                Publish
                            </Button>
                        </>
                    }
                />
            )}
            {dialog === 'delete' && (
                <Dialog
                    title={`Delete ${automation.name}?`}
                    lead={
                        running > 0
                            ? `${peopleOf(running)} in it get nothing more. Its numbers go too.`
                            : 'Its numbers go too.'
                    }
                    onClose={() => setDialog(null)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setDialog(null)}>
                                Cancel
                            </Button>
                            <Button variant="danger" onClick={() => router.delete(path)}>
                                Delete
                            </Button>
                        </>
                    }
                />
            )}
        </AppLayout>
    );
}

const textLink = 'cursor-pointer self-start border-0 bg-transparent p-0 text-ui font-semibold text-ink underline';

/** The new version has a subject of its own, so one that was set on the step no longer counts. */
const use = (steps: AutomationStep[], step: AutomationStep, version: string) =>
    change(steps, step.id, { ...step, template_version_id: version, subject: undefined });

function starts({ draft: { trigger } }: Automation, list: ContactList | null) {
    switch (trigger.type) {
        case 'joined':
            return `When somebody joins ${list?.name ?? 'a list'}`;
        case 'api':
            return 'When your app starts it';
        case 'event':
            return trigger.event ? `When your app reports ${trigger.event}` : 'When your app reports an event';
    }
}

function startsFor({ kind, draft: { trigger } }: Automation, list: ContactList | null) {
    return [
        trigger.type === 'event' && trigger.where ? triggerSummary(trigger) : '',
        trigger.type !== 'joined' && kind === 'marketing' && list ? `Only people on ${list.name}` : '',
    ]
        .filter(Boolean)
        .join(' · ');
}

function whoGetsIt({ draft: { trigger } }: Automation, list: ContactList | null) {
    if (trigger.type === 'joined') {
        return `Everyone who joins ${list?.name ?? 'the list'} from now on gets this. People already on it don’t.`;
    }

    return 'It starts for people your app reports from now on.';
}

/** The automation's name, changed where it is. */
function Name({ name: saved, onSave }: { name: string; onSave: (name: string) => void }) {
    const [name, setName] = useState(saved);

    return (
        <input
            aria-label="Name of the automation"
            maxLength={120}
            value={name}
            onChange={(event) => setName(event.target.value)}
            onKeyDown={(event) => event.key === 'Enter' && event.currentTarget.blur()}
            onBlur={() => {
                if (name.trim() === '') {
                    setName(saved);
                } else if (name !== saved) {
                    onSave(name.trim());
                }
            }}
            className="field-sizing-content -ml-2 max-w-[52vw] truncate rounded-lg border border-transparent bg-transparent px-2 py-0.5 outline-none hover:border-line focus:border-primary focus:bg-surface"
            style={{ font: 'inherit', color: 'inherit' }}
        />
    );
}
