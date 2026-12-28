import { useState } from 'react';

import { entrySummary, triggerSummary } from '@/components/automations/flow';
import { EventField } from '@/components/automations/StepEditor';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import Field, { SelectField } from '@/components/ui/Field';
import RadioCards from '@/components/ui/RadioCards';
import Select from '@/components/ui/Select';
import SettingRow, { useOpenRow } from '@/components/ui/SettingRow';
import type { Automation, AutomationFlow, AutomationTrigger, ContactList, FilterOptions, SenderOption } from '@/types';

export type AutomationChanges = Partial<Pick<Automation, 'name' | 'kind' | 'list_id' | 'from_address' | 'draft'>>;

interface Props {
    automation: Automation;
    lists: ContactList[];
    senders: SenderOption[];
    filters: FilterOptions;
    saving: boolean;
    errors: Partial<Record<string, string>>;
    onSave: (changes: AutomationChanges, done: () => void) => void;
}

export default function AutomationSettings({ automation, lists, senders, filters, saving, errors, onSave }: Props) {
    const open = useOpenRow();
    const { draft } = automation;
    const list = lists.find(({ id }) => id === automation.list_id) ?? null;
    const addresses = [
        ...new Set([
            ...(automation.from_address ? [automation.from_address] : []),
            ...senders.filter((sender) => sender.verified).flatMap((sender) => sender.addresses),
        ]),
    ];
    const saveDraft = (changes: Partial<AutomationFlow>, close: () => void) =>
        onSave({ draft: { ...draft, ...changes } }, close);

    return (
        <Card flush>
            <SettingRow label="Starts when" value={triggerSummary(draft.trigger, list)} {...open.row('trigger')}>
                {(close) => (
                    <TriggerEditor
                        id={automation.id}
                        trigger={draft.trigger}
                        hasList={automation.kind === 'marketing'}
                        known={filters.events}
                        saving={saving}
                        onSave={(trigger) => saveDraft({ trigger }, close)}
                    />
                )}
            </SettingRow>
            <SettingRow
                label="Writes to"
                value={automation.kind === 'account' ? 'Customers, about their account' : (list?.name ?? 'Pick a list')}
                problem={automation.kind === 'marketing' && !list}
                info={
                    <>
                        <span>
                            <b>A list:</b> only people subscribed to it get the emails, and leaving the list ends the
                            automation for them.
                        </span>
                        <span>
                            <b>Customers:</b> for what people need to know, such as a trial that ends. These have no
                            unsubscribe link, so keep offers out of them.
                        </span>
                    </>
                }
                {...open.row('audience')}
            >
                {(close) => (
                    <AudienceEditor
                        automation={automation}
                        lists={lists}
                        saving={saving}
                        error={errors.kind ?? errors.list_id}
                        onSave={(changes) => onSave(changes, close)}
                    />
                )}
            </SettingRow>
            <SettingRow
                label="From"
                value={automation.from_address || 'Pick an address'}
                problem={!automation.from_address}
                {...open.row('from')}
            >
                {(close) => (
                    <Select
                        label="Address"
                        options={addresses.map((address) => ({ value: address, label: address }))}
                        value={automation.from_address}
                        onChange={(from_address) => onSave({ from_address }, close)}
                        error={errors.from_address}
                    />
                )}
            </SettingRow>
            <SettingRow
                label="Each person"
                value={[entrySummary(draft), draft.leave_on ? `leaves on ${draft.leave_on}` : '']
                    .filter(Boolean)
                    .join(', ')}
                {...open.row('entry')}
            >
                {(close) => (
                    <EntryEditor
                        flow={draft}
                        known={filters.events}
                        saving={saving}
                        onSave={(changes) => saveDraft(changes, close)}
                    />
                )}
            </SettingRow>
        </Card>
    );
}

function TriggerEditor({
    id,
    trigger: saved,
    hasList,
    known,
    saving,
    onSave,
}: {
    id: string;
    trigger: AutomationTrigger;
    hasList: boolean;
    known: string[];
    saving: boolean;
    onSave: (trigger: AutomationTrigger) => void;
}) {
    const [trigger, setTrigger] = useState(saved);
    const [[name, value], setWhere] = useState(Object.entries(saved.where ?? {})[0] ?? ['', '']);
    const save = () =>
        onSave(
            trigger.type === 'event'
                ? { ...trigger, where: name.trim() ? { [name.trim()]: value.trim() } : undefined }
                : { type: trigger.type },
        );

    return (
        <>
            <SelectField
                label="Starts when"
                value={trigger.type}
                onChange={(event) => setTrigger({ ...trigger, type: event.target.value as AutomationTrigger['type'] })}
            >
                {hasList && <option value="joined">Somebody joins the list</option>}
                <option value="event">Your app reports an event</option>
                <option value="api">Your app starts it for somebody</option>
            </SelectField>
            {trigger.type === 'joined' && (
                <p className="m-0 text-ui text-ink-muted">Imported contacts don’t start it. People who confirm do.</p>
            )}
            {trigger.type === 'event' && (
                <>
                    <EventField
                        label="Event"
                        value={trigger.event ?? ''}
                        known={known}
                        hint="Your app sends it with POST /v1/events."
                        onChange={(event) => setTrigger({ ...trigger, event })}
                    />
                    <div className="grid grid-cols-2 gap-2.5">
                        <Field
                            label="Only where"
                            placeholder="plan"
                            value={name}
                            onChange={(event) => setWhere([event.target.value, value])}
                        />
                        <Field
                            label="is"
                            placeholder="pro"
                            value={value}
                            onChange={(event) => setWhere([name, event.target.value])}
                        />
                    </div>
                </>
            )}
            {trigger.type === 'api' && (
                <>
                    <CopyField value={`POST /v1/automations/${id}/enrollments`} />
                    <p className="m-0 text-ui text-ink-muted">
                        With an email in the body. See{' '}
                        <a href="/docs/api#post-automations-automation-enrollments">the API docs</a>.
                    </p>
                </>
            )}
            <div>
                <Button disabled={saving} onClick={save}>
                    Save
                </Button>
            </div>
        </>
    );
}

function AudienceEditor({
    automation,
    lists,
    saving,
    error,
    onSave,
}: {
    automation: Automation;
    lists: ContactList[];
    saving: boolean;
    error?: string;
    onSave: (changes: AutomationChanges) => void;
}) {
    const [kind, setKind] = useState(automation.kind);
    const [list, setList] = useState(automation.list_id ?? '');
    const save = () => {
        const steps = kind === automation.kind ? automation.draft.steps : automation.draft.steps.map(withoutEmail);
        const trigger =
            kind === 'account' && automation.draft.trigger.type === 'joined'
                ? { type: 'event' as const }
                : automation.draft.trigger;
        onSave({
            kind,
            list_id: kind === 'marketing' ? list || null : null,
            draft: { ...automation.draft, trigger, steps },
        });
    };

    return (
        <>
            <RadioCards
                name="kind"
                value={kind}
                onChange={setKind}
                options={[
                    { value: 'marketing', title: 'A list', description: 'Newsletters, tips and offers.' },
                    {
                        value: 'account',
                        title: 'Customers, about their account',
                        description: 'Trials, payments and setup.',
                    },
                ]}
            />
            {kind === 'marketing' && (
                <Select
                    label="List"
                    options={lists.map(({ id, name }) => ({ value: id, label: name }))}
                    value={list}
                    onChange={setList}
                />
            )}
            {kind !== automation.kind && (
                <p className="m-0 text-ui text-ink-muted">You’ll pick its emails again: these use other templates.</p>
            )}
            {error && <span className="text-xs text-bad">{error}</span>}
            <div>
                <Button disabled={saving} onClick={save}>
                    Save
                </Button>
            </div>
        </>
    );
}

function withoutEmail(step: AutomationFlow['steps'][number]): AutomationFlow['steps'][number] {
    return {
        ...step,
        template_version_id: undefined,
        yes: step.yes?.map(withoutEmail),
        no: step.no?.map(withoutEmail),
    };
}

function EntryEditor({
    flow,
    known,
    saving,
    onSave,
}: {
    flow: AutomationFlow;
    known: string[];
    saving: boolean;
    onSave: (changes: Partial<AutomationFlow>) => void;
}) {
    const [entry, setEntry] = useState(flow.entry);
    const [leaveOn, setLeaveOn] = useState(flow.leave_on ?? '');

    return (
        <>
            <SelectField
                label="Can go through it"
                value={entry.rule}
                onChange={(event) => setEntry({ days: 30, ...entry, rule: event.target.value as typeof entry.rule })}
                hint="Nobody is in it twice at the same time."
            >
                <option value="once">Once</option>
                <option value="again">Every time it starts</option>
                <option value="after_days">Again after a number of days</option>
            </SelectField>
            {entry.rule === 'after_days' && (
                <Field
                    label="Days"
                    type="number"
                    min={1}
                    value={entry.days ?? 30}
                    onChange={(event) => setEntry({ ...entry, days: Number(event.target.value) })}
                />
            )}
            <EventField
                label="Leaves early when"
                value={leaveOn}
                known={known}
                hint="Such as subscription_started. Leave empty to keep everyone to the end."
                onChange={setLeaveOn}
            />
            <div>
                <Button disabled={saving} onClick={() => onSave({ entry, leave_on: leaveOn || undefined })}>
                    Save
                </Button>
            </div>
        </>
    );
}
