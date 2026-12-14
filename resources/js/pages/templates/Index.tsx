import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import { type AiPanel, ConnectDrawer } from '@/components/EditWithAI';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import RadioCards from '@/components/ui/RadioCards';
import AppLayout from '@/layouts/AppLayout';
import { useQuery, useWorkspace } from '@/lib/hooks';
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
    const [creating, setCreating] = useState(useQuery().has('new'));
    const [connecting, setConnecting] = useState(false);

    return (
        <AppLayout title="Templates">
            <PageHeader
                title="Templates"
                description="Edit here or with Claude or Codex. Campaigns only use approved versions."
                actions={
                    <>
                        <Button variant="secondary" onClick={() => setConnecting(true)}>
                            ✦ Edit with Claude or Codex
                        </Button>
                        {can_edit && <Button onClick={() => setCreating(true)}>+ New template</Button>}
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
                                    <span className="block font-mono text-xs text-ink-muted">{template.slug}</span>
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
            {connecting && <ConnectDrawer ai={ai} onClose={() => setConnecting(false)} />}
        </AppLayout>
    );
}

function NewTemplate({ onClose }: { onClose: () => void }) {
    const { base } = useWorkspace();
    const form = useForm<{ name: string; kind: TemplateKind }>({ name: '', kind: 'marketing' });

    return (
        <FormDrawer
            title="New template"
            onClose={onClose}
            onSubmit={() => form.post(`${base}/templates`)}
            submitLabel="Create template"
            submitting={form.processing}
        >
            <Field
                label="Name"
                autoFocus
                value={form.data.name}
                onChange={(event) => form.setData('name', event.target.value)}
                error={form.errors.name}
            />
            <RadioCards
                name="kind"
                value={form.data.kind}
                onChange={(kind) => form.setData('kind', kind)}
                options={[
                    {
                        value: 'marketing',
                        title: 'Marketing',
                        description: 'For campaigns to your lists. Needs an unsubscribe link.',
                    },
                    {
                        value: 'transactional',
                        title: 'Transactional',
                        description: 'Receipts, sign-in codes and other mail your app sends through the API.',
                    },
                ]}
            />
        </FormDrawer>
    );
}
