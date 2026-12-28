import { Link } from '@inertiajs/react';
import { useState } from 'react';

import FilterEditor, { blank } from '@/components/marketing/FilterEditor';
import Button from '@/components/ui/Button';
import Field, { CheckboxField, SelectField } from '@/components/ui/Field';
import Select from '@/components/ui/Select';
import type { ApprovedEmail, AutomationStep, ContactList, FilterOptions, WaitUnit } from '@/types';

export interface EditorOptions {
    emails: ApprovedEmail[];
    lists: ContactList[];
    endpoints: { id: string; url: string; description: string | null }[];
    filters: FilterOptions;
    timeZone: string;
    /** Whether people are on a list the automation writes to. */
    hasList: boolean;
    developers: string;
}

/** The controls of one step. Nothing is kept until it's saved. */
export default function StepEditor({
    step: saved,
    options,
    afterEmail,
    saving,
    saveLabel = 'Save',
    onSave,
    onCancel,
}: {
    step: AutomationStep;
    options: EditorOptions;
    /** Whether an email comes before it that it can ask about. */
    afterEmail: boolean;
    saving: boolean;
    saveLabel?: string;
    onSave: (step: AutomationStep) => void;
    onCancel: () => void;
}) {
    const [step, setStep] = useState(saved);
    const set = (changes: Partial<AutomationStep>) => setStep((current) => ({ ...current, ...changes }));

    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(event) => {
                event.preventDefault();
                onSave(step);
            }}
        >
            <Controls step={step} set={set} options={options} afterEmail={afterEmail} />
            <div className="flex justify-end gap-2">
                <Button variant="secondary" onClick={onCancel}>
                    Cancel
                </Button>
                <Button type="submit" disabled={saving}>
                    {saveLabel}
                </Button>
            </div>
        </form>
    );
}

interface ControlsProps {
    step: AutomationStep;
    set: (changes: Partial<AutomationStep>) => void;
    options: EditorOptions;
    afterEmail: boolean;
}

function Controls(props: ControlsProps) {
    const { step, set, options } = props;
    switch (step.type) {
        case 'wait':
            return (
                <>
                    <Duration step={step} set={set} />
                    <div className="grid grid-cols-2 items-end gap-2.5">
                        <Field
                            label="Until"
                            type="time"
                            value={step.at ?? ''}
                            onChange={(event) => set({ at: event.target.value })}
                            hint={options.timeZone}
                        />
                    </div>
                    <CheckboxField
                        label="Skip Saturday and Sunday"
                        checked={step.weekdays ?? false}
                        onChange={(event) => set({ weekdays: event.target.checked })}
                    />
                </>
            );
        case 'wait_for':
            return (
                <>
                    <EventField
                        label="Event"
                        value={step.event ?? ''}
                        known={options.filters.events}
                        onChange={(event) => set({ event })}
                    />
                    <Duration label="For up to" step={step} set={set} />
                </>
            );
        case 'if':
            return <IfControls {...props} />;
        case 'update':
            return <UpdateControls {...props} />;
        case 'webhook':
            return options.endpoints.length > 0 ? (
                <Select
                    label="Webhook endpoint"
                    options={options.endpoints.map(({ id, url, description }) => ({
                        value: id,
                        label: description ?? url,
                        detail: description ? url : undefined,
                    }))}
                    value={step.endpoint_id ?? ''}
                    onChange={(endpoint_id) => set({ endpoint_id })}
                    hint="It gets an automation.step event with the contact and what started this."
                />
            ) : (
                <p className="m-0 text-ui text-ink-muted">
                    Add a webhook endpoint under <Link href={options.developers}>Developers</Link> first.
                </p>
            );
        default:
            return null;
    }
}

function Duration({ label = 'For', step, set }: { label?: string } & Pick<ControlsProps, 'step' | 'set'>) {
    return (
        <div className="grid grid-cols-2 gap-2.5">
            <Field
                label={label}
                type="number"
                min={0}
                value={step.amount ?? 0}
                onChange={(event) => set({ amount: Number(event.target.value) })}
            />
            <SelectField
                label="Unit"
                value={step.unit ?? 'days'}
                onChange={(event) => set({ unit: event.target.value as WaitUnit })}
            >
                <option value="minutes">Minutes</option>
                <option value="hours">Hours</option>
                <option value="days">Days</option>
            </SelectField>
        </div>
    );
}

export function EventField({
    label,
    value,
    known,
    hint,
    onChange,
}: {
    label: string;
    value: string;
    known: string[];
    hint?: string;
    onChange: (value: string) => void;
}) {
    const list = `events-${label.toLowerCase().replaceAll(' ', '-')}`;

    return (
        <>
            <Field
                label={label}
                mono
                list={list}
                placeholder="trial_ending"
                autoCapitalize="none"
                value={value}
                onChange={(event) => onChange(event.target.value.toLowerCase().replaceAll(' ', '_'))}
                hint={hint}
            />
            <datalist id={list}>
                {known.map((name) => (
                    <option key={name} value={name} />
                ))}
            </datalist>
        </>
    );
}

function IfControls({ step, set, options, afterEmail }: ControlsProps) {
    const asks = step.last_email ?? 'contact';
    const ask = (question: 'open' | 'click' | 'contact') =>
        set(
            question === 'contact'
                ? { last_email: undefined, amount: undefined, unit: undefined, filter: step.filter ?? blank }
                : {
                      last_email: question,
                      amount: step.last_email ? step.amount : 3,
                      unit: step.last_email ? step.unit : 'days',
                      filter: undefined,
                  },
        );

    return (
        <>
            <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
                <legend className="mb-2 p-0 text-ui font-semibold">What should it check?</legend>
                {afterEmail && (
                    <>
                        <Question checked={asks === 'open'} onPick={() => ask('open')}>
                            Did they open the last email?
                        </Question>
                        <Question checked={asks === 'click'} onPick={() => ask('click')}>
                            Did they click in it?
                        </Question>
                    </>
                )}
                <Question checked={asks === 'contact'} onPick={() => ask('contact')} hint="A field, a list or a tag">
                    Something about the contact
                </Question>
            </fieldset>
            {step.filter && (
                <FilterEditor filter={step.filter} options={options.filters} onChange={(filter) => set({ filter })} />
            )}
            {step.last_email && (
                <label className="flex flex-wrap items-center gap-2 text-ui">
                    Wait up to
                    <input
                        type="number"
                        min={0}
                        max={365}
                        aria-label="How long to wait for an answer"
                        value={step.amount ?? 0}
                        onChange={(event) => set({ amount: Number(event.target.value), unit: step.unit ?? 'days' })}
                        className="h-9 w-16 rounded-lg border border-line bg-surface px-2 text-center text-ui outline-none focus:border-primary"
                    />
                    {step.unit ?? 'days'} for an answer
                </label>
            )}
        </>
    );
}

function Question({
    checked,
    onPick,
    hint,
    children,
}: {
    checked: boolean;
    onPick: () => void;
    hint?: string;
    children: React.ReactNode;
}) {
    return (
        <label
            className={`flex cursor-pointer items-start gap-2.5 rounded-control border px-3 py-2.5 text-ui ${checked ? 'border-primary bg-fill' : 'border-line hover:bg-fill'}`}
        >
            <input type="radio" name="question" checked={checked} onChange={onPick} className="mt-1" />
            <span>
                <span className="font-semibold">{children}</span>
                {hint && <span className="block text-ink-muted">{hint}</span>}
            </span>
        </label>
    );
}

function UpdateControls({ step, set, options }: ControlsProps) {
    const [fields, setFields] = useState(
        Object.entries(step.set ?? {}).length > 0 ? Object.entries(step.set ?? {}) : [['', '']],
    );
    const change = (next: string[][]) => {
        setFields(next as [string, string][]);
        set({
            set: Object.fromEntries(
                next.filter(([name]) => name.trim() !== '').map(([name, value]) => [name.trim(), value]),
            ),
        });
    };

    return (
        <>
            {fields.map(([name, value], index) => (
                // Fields have no identity of their own, and are only added at the end.
                // eslint-disable-next-line react/no-array-index-key
                <div key={index} className="grid grid-cols-2 gap-2.5">
                    <Field
                        label="Field"
                        list="contact-fields"
                        placeholder="plan"
                        value={name}
                        onChange={(event) => change(fields.with(index, [event.target.value, value]))}
                    />
                    <Field
                        label="Becomes"
                        placeholder="pro"
                        value={value}
                        onChange={(event) => change(fields.with(index, [name, event.target.value]))}
                    />
                </div>
            ))}
            <datalist id="contact-fields">
                {options.filters.attributes.map((name) => (
                    <option key={name} value={name} />
                ))}
            </datalist>
            <div>
                <Button variant="secondary" size="sm" onClick={() => change([...fields, ['', '']])}>
                    Add a field
                </Button>
            </div>
            {options.lists.length > 0 && (
                <Select
                    label="Ask them to join"
                    options={[
                        { value: '', label: 'No list' },
                        ...options.lists.map((list) => ({ value: list.id, label: list.name })),
                    ]}
                    value={step.join_id ?? ''}
                    onChange={(id) => set({ join_id: id || undefined })}
                    hint={
                        step.join_id ? 'They get the list’s confirmation email, and join once they click.' : undefined
                    }
                />
            )}
            {options.hasList && (
                <CheckboxField
                    label="Take them off the list"
                    description="This ends the automation for them."
                    checked={step.leave ?? false}
                    onChange={(event) => set({ leave: event.target.checked })}
                />
            )}
        </>
    );
}
