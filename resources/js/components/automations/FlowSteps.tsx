import { useState } from 'react';

import {
    all,
    change,
    counted,
    detailOf,
    insert,
    move,
    newStep,
    stepTypes,
    titleOf,
    type Place,
} from '@/components/automations/flow';
import StepEditor, { type EditorOptions } from '@/components/automations/StepEditor';
import Button from '@/components/ui/Button';
import Icon, { type IconName } from '@/components/ui/Icon';
import Menu from '@/components/ui/Menu';
import { number } from '@/lib/format';
import type { AutomationStep, AutomationToDo, StepCount, StepType } from '@/types';

interface Props {
    steps: AutomationStep[];
    /** What people did so far, or null when it was never on. */
    counts: StepCount[] | null;
    todos: AutomationToDo[];
    options: EditorOptions;
    saving: boolean;
    open: string | null;
    onOpen: (id: string | null) => void;
    onWrite: (step: AutomationStep) => void;
    onChange: (steps: AutomationStep[], done?: () => void) => void;
}

/** What comes around a step: the last email before it, if that's certain, and the step it goes on to. */
interface Around {
    email: AutomationStep | null;
    afterEmail: boolean;
    next: AutomationStep | null;
}

/** What an automation does, from top to bottom. The two sides of a choice stand next to each other. */
export default function Flow({ steps, counts, todos, options, saving, open, onOpen, onWrite, onChange }: Props) {
    const [adding, setAdding] = useState<string | null>(null);
    const [draft, setDraft] = useState<AutomationStep | null>(null);

    const pick = (place: Place, type: StepType, afterEmail: boolean) => {
        const step = newStep(type, afterEmail);
        if (type === 'send' || type === 'exit') {
            setAdding(null);
            onChange(insert(steps, place, step), () => type === 'send' && onWrite(step));
        } else {
            setDraft(step);
        }
    };
    const forked = (id: string) =>
        all(steps).some((step) => step.id === id && (step.type === 'if' || step.type === 'wait_for'));
    const adder = (place: Place, { afterEmail }: Pick<Around, 'afterEmail'>, look: 'plus' | 'button', end: boolean) => {
        const key = JSON.stringify(place);
        const close = () => {
            setAdding(null);
            setDraft(null);
        };
        if (adding !== key) {
            return (
                <AddButton
                    look={look}
                    afterBoth={place !== 'start' && 'after' in place && forked(place.after)}
                    onClick={() => {
                        onOpen(null);
                        setDraft(null);
                        setAdding(key);
                    }}
                />
            );
        }

        return (
            <>
                <Line />
                <div className="rounded-[14px] border border-primary bg-surface p-2 shadow-card">
                    {draft ? (
                        <div className="p-2">
                            <b className="mb-3 flex items-center gap-2 font-semibold">
                                <Icon name={stepTypes[draft.type].icon} className="size-4 text-ink-muted" />
                                {stepTypes[draft.type].label}
                            </b>
                            <StepEditor
                                step={draft}
                                options={options}
                                afterEmail={afterEmail}
                                saving={saving}
                                saveLabel="Add"
                                onCancel={close}
                                onSave={(step) => onChange(insert(steps, place, step), close)}
                            />
                        </div>
                    ) : (
                        <AddMenu canEnd={end} onPick={(type) => pick(place, type, afterEmail)} onClose={close} />
                    )}
                </div>
                {look === 'plus' && <Line />}
            </>
        );
    };

    const column = (list: AutomationStep[], start: Place, around: Around, depth: number): React.ReactNode => {
        let { email, afterEmail } = around;
        const inBranch = depth > 0;
        const last = list.at(-1);

        return (
            <>
                {list.length > 0 && adder(start, { afterEmail }, 'plus', false)}
                {list.map((step, index) => {
                    const before: Around = { email, afterEmail, next: list[index + 1] ?? around.next };
                    if (step.type === 'send') {
                        email = step;
                        afterEmail = true;
                    }
                    const forks = step.type === 'if' || step.type === 'wait_for';
                    if (all([...(step.yes ?? []), ...(step.no ?? [])]).some(({ type }) => type === 'send')) {
                        // Which email came last then depends on the side they took.
                        email = null;
                        afterEmail = true;
                    }

                    return (
                        <div key={step.id}>
                            {card(step, list, index, before, inBranch)}
                            {forks && fork(step, before, depth)}
                            {index < list.length - 1 && adder({ after: step.id }, { afterEmail }, 'plus', false)}
                        </div>
                    );
                })}
                {last?.type !== 'exit' && (
                    <>
                        {adding !== JSON.stringify(last ? { after: last.id } : start) && <Line />}
                        {adder(last ? { after: last.id } : start, { afterEmail }, 'button', inBranch)}
                    </>
                )}
            </>
        );
    };

    const card = (step: AutomationStep, list: AutomationStep[], index: number, around: Around, inBranch: boolean) => {
        const todo = todos.find(({ where }) => where === step.id);
        const inside = all([...(step.yes ?? []), ...(step.no ?? [])]).length;
        const isOpen = open === step.id;
        const press = step.type === 'send' ? () => onWrite(step) : () => onOpen(isOpen ? null : step.id);

        return (
            <FlowCard
                id={step.id}
                icon={stepTypes[step.type].icon}
                title={titleOf(step, { ...options, email: around.email })}
                detail={detailOf(step, options.emails)}
                todo={todo && (step.type === 'send' && !step.template_version_id ? 'Not written yet' : todo.text)}
                aside={counts ? counted(step, around.next, counts) : ''}
                narrow={inBranch}
                open={isOpen}
                onPress={step.type === 'exit' ? undefined : press}
                button={
                    step.type === 'send' && (
                        <Button size="sm" variant="secondary" className="relative z-1" onClick={() => onWrite(step)}>
                            {step.template_version_id ? 'Edit' : 'Write it'}
                        </Button>
                    )
                }
                menu={
                    <Menu
                        label={`More for ${titleOf(step, { ...options, email: around.email })}`}
                        items={[
                            ...(index > 0
                                ? [{ label: 'Move up', onSelect: () => onChange(move(steps, step.id, -1)) }]
                                : []),
                            ...(index < list.length - 1
                                ? [{ label: 'Move down', onSelect: () => onChange(move(steps, step.id, 1)) }]
                                : []),
                            {
                                label: inside > 0 ? `Delete with ${inside} inside` : 'Delete',
                                danger: true,
                                onSelect: () => onChange(change(steps, step.id, null)),
                            },
                        ]}
                    />
                }
            >
                {isOpen && step.type !== 'send' && (
                    <StepEditor
                        step={step}
                        options={options}
                        afterEmail={around.afterEmail}
                        saving={saving}
                        onCancel={() => onOpen(null)}
                        onSave={(next) => onChange(change(steps, step.id, next), () => onOpen(null))}
                    />
                )}
            </FlowCard>
        );
    };

    const fork = (step: AutomationStep, around: Around, depth: number) => {
        // Only the outermost choice has the room for two columns.
        const wide = depth === 0;
        const count = counts?.find((count) => count.step_id === step.id);

        return (
            <div className={wide ? 'lg:-mx-[100px] lg:grid lg:grid-cols-2' : undefined}>
                {(['yes', 'no'] as const).map((side) => (
                    <div
                        key={side}
                        className={`mt-3 ml-3 border-l-2 pl-3 ${side === 'yes' ? 'border-ok' : 'border-bad'} ${
                            wide
                                ? `lg:flex lg:flex-col lg:mt-0 lg:ml-0 lg:border-l-0 ${side === 'yes' ? 'lg:pr-2.5 lg:pl-0' : 'lg:pr-0 lg:pl-2.5'}`
                                : ''
                        }`}
                    >
                        {wide && (
                            <span
                                aria-hidden
                                className={`hidden h-6 border-t-0 border-field lg:block ${side === 'yes' ? '-mr-2.5 ml-[50%] rounded-tl-lg border-l-2' : 'mr-[50%] -ml-2.5 rounded-tr-lg border-r-2'} lg:border-t-2`}
                            />
                        )}
                        <div className={wide ? 'lg:text-center' : undefined}>
                            <span
                                className={`inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-semibold ${side === 'yes' ? 'bg-ok-bg text-ok' : 'bg-bad-bg text-bad'}`}
                            >
                                {side === 'yes' ? 'Yes' : 'No'}
                                {count && <span className="tabular-nums">{number(count[side])}</span>}
                            </span>
                        </div>
                        {column(step[side] ?? [], { inside: step.id, side }, around, depth + 1)}
                        {wide && step[side]?.at(-1)?.type !== 'exit' && (
                            <span
                                aria-hidden
                                className={`hidden min-h-6 flex-1 border-b-2 border-field lg:block ${side === 'yes' ? '-mr-2.5 ml-[50%] rounded-bl-lg border-l-2' : 'mr-[50%] -ml-2.5 rounded-br-lg border-r-2'}`}
                            />
                        )}
                    </div>
                ))}
            </div>
        );
    };

    return column(steps, 'start', { email: null, afterEmail: false, next: null }, 0);
}

export function FlowCard({
    id,
    icon,
    title,
    detail = '',
    todo,
    aside,
    narrow = false,
    open,
    onPress,
    button,
    menu,
    children,
}: {
    id: string;
    icon: IconName;
    title: string;
    detail?: string;
    /** What's left to do on it. */
    todo?: string;
    /** What people did here so far. */
    aside?: string;
    /** In half the width, what people did goes under the title. */
    narrow?: boolean;
    open: boolean;
    onPress?: () => void;
    button?: React.ReactNode;
    menu?: React.ReactNode;
    children?: React.ReactNode;
}) {
    return (
        <div
            id={`step-${id}`}
            className={`scroll-mt-32 rounded-[14px] border bg-surface shadow-card ${open ? 'border-primary' : 'border-line'}`}
        >
            <div className={`relative flex min-h-[60px] items-center gap-3 py-2 pl-4 ${menu ? 'pr-2' : 'pr-4'}`}>
                <Icon name={icon} className="size-5 flex-none text-ink-muted" />
                <span className="min-w-0 flex-1">
                    {onPress ? (
                        <button
                            type="button"
                            aria-expanded={open}
                            onClick={onPress}
                            className="block max-w-full cursor-pointer border-0 bg-transparent p-0 text-left font-semibold text-ink after:absolute after:inset-0 after:rounded-[14px]"
                        >
                            {title}
                        </button>
                    ) : (
                        <span className="block font-semibold">{title}</span>
                    )}
                    {todo ? (
                        <span className="block text-ui text-warn first-letter:uppercase">{todo}</span>
                    ) : (
                        detail && <span className="block truncate text-ui text-ink-muted">{detail}</span>
                    )}
                    {aside && (
                        <span className={`block text-ui text-ink-muted tabular-nums ${narrow ? '' : 'sm:hidden'}`}>
                            {aside}
                        </span>
                    )}
                </span>
                {aside && !narrow && (
                    <span className="flex-none text-ui text-ink-muted tabular-nums max-sm:hidden">{aside}</span>
                )}
                {button}
                {menu && <span className="relative z-1 flex-none">{menu}</span>}
            </div>
            {children && <div className="flex flex-col gap-3 border-t border-divider p-4">{children}</div>}
        </div>
    );
}

export function Line() {
    return <span aria-hidden className="mx-auto block h-4 w-0.5 bg-field" />;
}

/** Between two steps it's a line with a plus on it, and at the end a button in words. */
function AddButton({ look, afterBoth, onClick }: { look: 'plus' | 'button'; afterBoth: boolean; onClick: () => void }) {
    if (look === 'button') {
        return (
            <button
                type="button"
                onClick={onClick}
                className="flex h-11 w-full cursor-pointer items-center justify-center gap-1.5 rounded-[14px] border border-dashed border-field bg-transparent text-ui font-semibold text-ink-muted hover:bg-fill hover:text-ink"
            >
                <Icon name="plus" className="size-3.5" />
                {afterBoth ? 'Add a step after both' : 'Add a step'}
            </button>
        );
    }

    return (
        <button
            type="button"
            aria-label="Add a step here"
            title="Add a step here"
            onClick={onClick}
            className="group relative mx-auto grid h-9 w-24 cursor-pointer place-items-center border-0 bg-transparent p-0"
        >
            <span aria-hidden className="absolute inset-y-0 left-1/2 w-0.5 -translate-x-1/2 bg-field" />
            <span className="relative grid size-6 place-items-center rounded-full border border-field bg-surface text-ink-muted opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 [@media(hover:none)]:opacity-100">
                <Icon name="plus" className="size-3" />
            </span>
        </button>
    );
}

const common: { type: StepType; hint?: string }[] = [
    { type: 'send' },
    { type: 'wait' },
    { type: 'if', hint: 'Split by what people did' },
];
const rarer: StepType[] = ['wait_for', 'update', 'webhook'];

function AddMenu({
    canEnd,
    onPick,
    onClose,
}: {
    canEnd: boolean;
    onPick: (type: StepType) => void;
    onClose: () => void;
}) {
    const [more, setMore] = useState(false);
    const row =
        'flex min-h-11 w-full cursor-pointer items-center gap-3 rounded-lg border-0 bg-transparent px-3 py-1.5 text-left text-ui font-semibold text-ink hover:bg-fill';
    const choice = (type: StepType, hint?: string) => (
        <button key={type} type="button" className={row} onClick={() => onPick(type)}>
            <Icon name={stepTypes[type].icon} className="size-4.5 flex-none text-ink-muted" />
            <span>
                {stepTypes[type].label}
                {hint && <span className="block font-normal text-ink-muted">{hint}</span>}
            </span>
        </button>
    );

    return (
        <>
            {common.map(({ type, hint }) => choice(type, hint))}
            <div className="my-1 border-t border-divider" />
            {more ? (
                <>
                    {rarer.map((type) => choice(type))}
                    {canEnd && choice('exit')}
                </>
            ) : (
                <span className="flex items-center">
                    <button type="button" className={`${row} text-ink-muted`} onClick={() => setMore(true)}>
                        More
                        <Icon name="chevron-down" className="size-4" />
                    </button>
                    <button type="button" className={`${row} w-auto text-ink-muted`} onClick={onClose}>
                        Cancel
                    </button>
                </span>
            )}
        </>
    );
}
