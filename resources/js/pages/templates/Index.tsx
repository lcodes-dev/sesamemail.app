import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Choice } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import { type AiPanel, EditWithAIDrawer } from '@/components/EditWithAI';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { useWorkspace } from '@/lib/hooks';
import type { TemplateKind } from '@/types';

interface Row {
    id: string;
    name: string;
    slug: string;
    kind: TemplateKind;
    draft_number: number | null;
    approved_number: number | null;
}

export default function Index({ templates, can_edit, ai }: { templates: Row[]; can_edit: boolean; ai: AiPanel }) {
    const { base } = useWorkspace();
    const [creating, setCreating] = useState(false);
    const [connecting, setConnecting] = useState(false);

    return (
        <AppLayout title="Templates">
            <PageHeader
                title="Templates"
                description="Every save is a new version. Campaigns and the API only send approved versions."
                actions={
                    <>
                        <Button variant="secondary" onClick={() => setConnecting(true)}>
                            {ai.connected ? 'Edit with AI' : 'Connect Claude or Codex'}
                        </Button>
                        {can_edit && <Button onClick={() => setCreating(true)}>New template</Button>}
                    </>
                }
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Template</th>
                            <th>Type</th>
                            <th>Approved</th>
                            <th className="max-sm:hidden">Latest</th>
                        </tr>
                    </thead>
                    <tbody>
                        {templates.map((template) => (
                            <tr key={template.id}>
                                <td>
                                    <Link href={`${base}/templates/${template.id}`} className="font-semibold">
                                        {template.name}
                                    </Link>
                                    <span className="block font-mono text-[12px] text-ink-muted">{template.slug}</span>
                                </td>
                                <td className="capitalize">{template.kind}</td>
                                <td>
                                    {template.approved_number ? (
                                        <Pill tone="ok">v{template.approved_number}</Pill>
                                    ) : (
                                        <span className="text-ink-muted">Not yet</span>
                                    )}
                                </td>
                                <td className="max-sm:hidden">
                                    {template.draft_number === template.approved_number ? (
                                        <span className="text-ink-muted">Up to date</span>
                                    ) : (
                                        <Pill tone="warn">v{template.draft_number} to review</Pill>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {templates.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No templates yet.</p>}
            </Card>

            {creating && <NewTemplate onClose={() => setCreating(false)} />}
            {connecting && <EditWithAIDrawer ai={ai} onClose={() => setConnecting(false)} />}
        </AppLayout>
    );
}

function NewTemplate({ onClose }: { onClose: () => void }) {
    const { base } = useWorkspace();
    const form = useForm<{ name: string; kind: TemplateKind }>({ name: '', kind: 'marketing' });
    const submit = () => form.post(`${base}/templates`);

    return (
        <Drawer
            title="New template"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Create template
                    </Button>
                </>
            }
        >
            <form
                className="flex flex-col gap-3.5"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                <Field
                    label="Name"
                    autoFocus
                    value={form.data.name}
                    onChange={(event) => form.setData('name', event.target.value)}
                    error={form.errors.name}
                />
                <Choice
                    selected={form.data.kind === 'marketing'}
                    onSelect={() => form.setData('kind', 'marketing')}
                    title="Marketing"
                    detail="For campaigns to your lists. Needs an unsubscribe link."
                />
                <Choice
                    selected={form.data.kind === 'transactional'}
                    onSelect={() => form.setData('kind', 'transactional')}
                    title="Transactional"
                    detail="Receipts, sign-in codes and other mail your app sends through the API."
                />
            </form>
        </Drawer>
    );
}
