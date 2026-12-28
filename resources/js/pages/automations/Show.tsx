import { router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import AutomationSettings, { type AutomationChanges } from '@/components/automations/AutomationSettings';
import People from '@/components/automations/People';
import StepList from '@/components/automations/StepList';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Dialog from '@/components/ui/Dialog';
import Field from '@/components/ui/Field';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import Tabs from '@/components/ui/Tabs';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { statuses } from '@/pages/automations/Index';
import type {
    ApprovedEmail,
    Automation,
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
    /** What keeps the draft from going live, or "". */
    fix: string;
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
    const {
        automation,
        version,
        changed,
        fix,
        running,
        counts,
        people,
        emails,
        lists,
        endpoints,
        senders,
        filter_options,
    } = props;
    const { base } = useWorkspace();
    const errors: Partial<Record<string, string>> = usePage().props.errors;
    const [tab, setTab] = useState<'steps' | 'people'>('steps');
    const [dialog, setDialog] = useState<'publish' | 'rename' | 'delete' | null>(null);
    const [saving, setSaving] = useState(false);
    const path = `${base}/automations/${automation.id}`;
    const paused = automation.status === 'paused';

    const save = (changes: AutomationChanges, done?: () => void) => {
        const { name, kind, list_id, from_address, draft } = automation;
        router.put(
            path,
            { name, kind, list_id, from_address, draft, ...changes } as unknown as Record<string, string>,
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
    const resume = () => router.delete(`${path}/pause`, { preserveScroll: true });

    return (
        <AppLayout title={automation.name} parent={{ label: 'Automations', href: `${base}/automations` }}>
            <PageHeader
                title={automation.name}
                badge={<Pill status={automation.status}>{statuses[automation.status]}</Pill>}
                actions={
                    <>
                        <Menu
                            label="More"
                            items={[
                                { label: 'Rename', onSelect: () => setDialog('rename') },
                                ...(automation.status === 'active'
                                    ? [
                                          {
                                              label: 'Pause',
                                              onSelect: () =>
                                                  router.post(`${path}/pause`, {}, { preserveScroll: true }),
                                          },
                                      ]
                                    : []),
                                ...(paused && changed
                                    ? [{ label: 'Resume without the changes', onSelect: resume }]
                                    : []),
                                { label: 'Delete', danger: true, onSelect: () => setDialog('delete') },
                            ]}
                        />
                        {changed ? (
                            <Button
                                disabled={fix !== '' || saving}
                                onClick={() => (version && running > 0 ? setDialog('publish') : publish())}
                            >
                                {version ? 'Publish changes' : 'Turn on'}
                            </Button>
                        ) : (
                            paused && <Button onClick={resume}>Resume</Button>
                        )}
                    </>
                }
            />

            <div className="flex flex-col gap-3">
                {automation.problem && automation.status === 'active' && (
                    <Notice tone="bad" icon="info">
                        Emails wait: {automation.problem} They go out once it’s fixed.
                    </Notice>
                )}
                {errors.automation && <Notice tone="bad">{errors.automation}</Notice>}
                {changed && fix && (
                    <Notice tone="info" icon="info">
                        <b className="font-semibold">To do first.</b> {fix}
                    </Notice>
                )}
                {changed && !fix && version && (
                    <Notice tone="info" icon="info">
                        You have changes that aren’t published yet.
                    </Notice>
                )}
                {version && (
                    <Tabs
                        options={{ steps: 'Steps', people: running > 0 ? `People (${number(running)} now)` : 'People' }}
                        value={tab}
                        onChange={setTab}
                    />
                )}
                {tab === 'people' ? (
                    <People people={people} steps={automation.draft.steps} path={path} contacts={`${base}/contacts`} />
                ) : (
                    <>
                        <AutomationSettings
                            key={`${automation.kind}-${automation.list_id ?? ''}`}
                            automation={automation}
                            lists={lists}
                            senders={senders}
                            filters={filter_options}
                            saving={saving}
                            errors={errors}
                            onSave={save}
                        />
                        <Card title="Steps" flush>
                            <StepList
                                steps={automation.draft.steps}
                                counts={counts}
                                saving={saving}
                                options={{
                                    emails,
                                    lists,
                                    endpoints,
                                    filters: filter_options,
                                    timeZone: automation.draft.time_zone,
                                    hasList: automation.kind === 'marketing',
                                    templates: `${base}/templates`,
                                    developers: `${base}/developers`,
                                }}
                                onChange={(steps, done) => save({ draft: { ...automation.draft, steps } }, done)}
                            />
                        </Card>
                    </>
                )}
            </div>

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
                            ? `${number(running)} ${running === 1 ? 'person' : 'people'} in it get nothing more. Its numbers go too.`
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
            {dialog === 'rename' && (
                <Rename
                    name={automation.name}
                    error={errors.name}
                    onClose={() => setDialog(null)}
                    onSave={(name) => save({ name }, () => setDialog(null))}
                />
            )}
        </AppLayout>
    );
}

function Rename({
    name: saved,
    error,
    onClose,
    onSave,
}: {
    name: string;
    error?: string;
    onClose: () => void;
    onSave: (name: string) => void;
}) {
    const [name, setName] = useState(saved);

    return (
        <Dialog
            title="Rename automation"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={() => onSave(name)}>Save</Button>
                </>
            }
        >
            <Field
                label="Name"
                autoFocus
                value={name}
                onChange={(event) => setName(event.target.value)}
                error={error}
            />
        </Dialog>
    );
}
