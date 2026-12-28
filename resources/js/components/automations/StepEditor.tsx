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
    templates: string;
    developers: string;
}

/** The controls of one step. Nothing is kept until Save. */
export default function StepEditor({
    step: saved,
    options,
    saving,
    onSave,
}: {
    step: AutomationStep;
    options: EditorOptions;
    saving: boolean;
    onSave: (step: AutomationStep) => void;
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
            <Controls step={step} set={set} options={options} />
            {step.type !== 'exit' && (
                <div>
                    <Button type="submit" disabled={saving}>
                        Save
                    </Button>
                </div>
            )}
        </form>
    );
}

interface ControlsProps {
    step: AutomationStep;
    set: (changes: Partial<AutomationStep>) => void;
    options: EditorOptions;
}

function Controls(props: ControlsProps) {
    const { step, set, options } = props;
    switch (step.type) {
        case 'send':
            return <SendControls {...props} />;
        case 'wait':
            return (
                <>
                    <Duration step={step} set={set} />
                    <div className="grid grid-cols-2 items-end gap-2.5">
                        <Field
                            label="Then until"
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
                    Add a webhook endpoint under <a href={options.developers}>Developers</a> first.
                </p>
            );
        case 'exit':
            return <p className="m-0 text-ui text-ink-muted">Nothing after this happens for them.</p>;
    }
}

function SendControls({ step, set, options }: ControlsProps) {
    const [ownSubject, setOwnSubject] = useState(Boolean(step.subject));
    const picked = options.emails.find((email) => email.version_id === step.template_version_id);
    const newest =
        picked &&
        options.emails.find((email) => email.template_id === picked.template_id && email.number > picked.number);

    if (options.emails.length === 0) {
        return (
            <p className="m-0 text-ui text-ink-muted">
                Approve an email under <a href={options.templates}>Templates</a> first.
            </p>
        );
    }

    return (
        <>
            <Select
                label="Email"
                searchable
                options={options.emails.map((email) => ({
                    value: email.version_id,
                    label: `${email.template} v${email.number}`,
                    detail: email.subject,
                }))}
                value={step.template_version_id ?? ''}
                onChange={(template_version_id) => set({ template_version_id })}
                hint={newest ? `Version ${newest.number} is approved. Pick it to send that one.` : undefined}
            />
            <CheckboxField
                label="Use another subject"
                checked={ownSubject}
                onChange={(event) => {
                    setOwnSubject(event.target.checked);
                    if (!event.target.checked) {
                        set({ subject: undefined });
                    }
                }}
            />
            {ownSubject && (
                <Field
                    label="Subject"
                    value={step.subject ?? ''}
                    placeholder={picked?.subject}
                    onChange={(event) => set({ subject: event.target.value })}
                />
            )}
        </>
    );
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

function IfControls({ step, set, options }: ControlsProps) {
    const asks = step.last_email ?? 'contact';

    return (
        <>
            <SelectField
                label="Ask"
                value={asks}
                onChange={(event) =>
                    set(
                        event.target.value === 'contact'
                            ? { last_email: undefined, filter: step.filter ?? blank }
                            : { last_email: event.target.value as 'open' | 'click', filter: undefined },
                    )
                }
            >
                <option value="open">Did they open the last email?</option>
                <option value="click">Did they click in the last email?</option>
                <option value="contact">Something about the contact</option>
            </SelectField>
            {step.filter && (
                <FilterEditor filter={step.filter} options={options.filters} onChange={(filter) => set({ filter })} />
            )}
        </>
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
