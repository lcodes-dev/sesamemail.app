import { useState } from 'react';

import {
    all,
    change,
    counted,
    insert,
    move,
    nameOf,
    newStep,
    stepTypes,
    summary,
    type Place,
} from '@/components/automations/flow';
import StepEditor, { type EditorOptions } from '@/components/automations/StepEditor';
import Icon from '@/components/ui/Icon';
import Menu from '@/components/ui/Menu';
import { useOpenRow } from '@/components/ui/SettingRow';
import type { AutomationStep, StepCount, StepType } from '@/types';

interface Props {
    steps: AutomationStep[];
    counts: StepCount[];
    options: EditorOptions;
    saving: boolean;
    onChange: (steps: AutomationStep[], done?: () => void) => void;
}

/** What an automation does, from top to bottom. Yes and no are indented under the question they answer. */
export default function StepList({ steps, counts, options, saving, onChange }: Props) {
    const open = useOpenRow();
    const [adding, setAdding] = useState<string | null>(null);
    const add = (place: Place, type: StepType) => {
        const step = newStep(type);
        setAdding(null);
        onChange(insert(steps, place, step), () => type !== 'exit' && open.show(step.id));
    };
    const adder = (place: Place, inBranch: boolean) => {
        const key = JSON.stringify(place);

        return (
            <AddStep
                open={adding === key}
                inBranch={inBranch}
                onToggle={() => setAdding(adding === key ? null : key)}
                onPick={(type) => add(place, type)}
            />
        );
    };

    const branch = (branchSteps: AutomationStep[], start: Place, inBranch: boolean): React.ReactNode => (
        <>
            {adder(start, inBranch)}
            {branchSteps.map((step, index) => {
                const { label, icon } = stepTypes[step.type];
                const { open: isOpen, onToggle } = open.row(step.id);
                const did = counted(
                    step,
                    counts.find((count) => count.step_id === step.id),
                );
                const forks = step.type === 'if' || step.type === 'wait_for';
                const inside = all([...(step.yes ?? []), ...(step.no ?? [])]).length;

                return (
                    <div key={step.id}>
                        <div className="rounded-control border border-line bg-surface">
                            <div className="flex min-h-11 items-center gap-2.5 py-1.5 pr-1.5 pl-3 text-ui">
                                <Icon name={icon} className="size-4 flex-none text-ink-muted" />
                                <button
                                    type="button"
                                    aria-expanded={isOpen}
                                    onClick={() => onToggle(!isOpen)}
                                    className="flex min-w-0 flex-1 cursor-pointer flex-col border-0 bg-transparent p-0 py-0.5 text-left"
                                >
                                    <span className="max-w-full truncate">
                                        <b className="font-semibold">{nameOf(step)}</b>
                                        <span className="ml-2 text-ink-muted">
                                            {summary(step, options.emails, options.filters)}
                                        </span>
                                    </span>
                                    {did && <span className="text-xs text-ink-muted tabular-nums">{did}</span>}
                                </button>
                                <Menu
                                    label={`More for ${label}`}
                                    items={[
                                        ...(index > 0
                                            ? [{ label: 'Move up', onSelect: () => onChange(move(steps, step.id, -1)) }]
                                            : []),
                                        ...(index < branchSteps.length - 1
                                            ? [
                                                  {
                                                      label: 'Move down',
                                                      onSelect: () => onChange(move(steps, step.id, 1)),
                                                  },
                                              ]
                                            : []),
                                        {
                                            label: inside > 0 ? `Delete with ${inside} inside` : 'Delete',
                                            danger: true,
                                            onSelect: () => onChange(change(steps, step.id, null)),
                                        },
                                    ]}
                                />
                            </div>
                            {isOpen && (
                                <div className="border-t border-divider px-3.5 py-3">
                                    <StepEditor
                                        step={step}
                                        options={options}
                                        saving={saving}
                                        onSave={(next) => onChange(change(steps, step.id, next), () => onToggle(false))}
                                    />
                                </div>
                            )}
                        </div>
                        {forks &&
                            (['yes', 'no'] as const).map((side) => (
                                <div key={side} className="mt-1.5 ml-4 border-l-2 border-line pl-3.5">
                                    <span className="text-xs font-semibold text-ink-muted">
                                        {side === 'yes'
                                            ? step.type === 'wait_for'
                                                ? 'It happened'
                                                : 'Yes'
                                            : step.type === 'wait_for'
                                              ? 'It didn’t'
                                              : 'No'}
                                    </span>
                                    {branch(step[side] ?? [], { inside: step.id, side }, true)}
                                </div>
                            ))}
                        {step.type !== 'exit' && adder({ after: step.id }, inBranch)}
                    </div>
                );
            })}
        </>
    );

    return <div className="px-3.5 py-2.5">{branch(steps, 'start', false)}</div>;
}

function AddStep({
    open,
    inBranch,
    onToggle,
    onPick,
}: {
    open: boolean;
    inBranch: boolean;
    onToggle: () => void;
    onPick: (type: StepType) => void;
}) {
    const offered = (Object.keys(stepTypes) as StepType[]).filter((type) => type !== 'exit' || inBranch);

    return (
        <div className="flex flex-wrap items-center gap-1.5 py-1.5 pl-1">
            <button
                type="button"
                aria-label="Add a step here"
                aria-expanded={open}
                title="Add a step here"
                onClick={onToggle}
                className="grid size-7 flex-none cursor-pointer place-items-center rounded-full border border-line bg-surface text-ink-muted hover:border-primary hover:text-ink"
            >
                <Icon name={open ? 'close' : 'plus'} className="size-3.5" />
            </button>
            {open &&
                offered.map((type) => (
                    <button
                        key={type}
                        type="button"
                        onClick={() => onPick(type)}
                        className="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-full border border-line bg-surface px-2.5 text-ui font-semibold hover:bg-fill"
                    >
                        <Icon name={stepTypes[type].icon} className="size-3.5 text-ink-muted" />
                        {stepTypes[type].label}
                    </button>
                ))}
        </div>
    );
}
