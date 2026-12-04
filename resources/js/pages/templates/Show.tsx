import { router, useForm, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import EditWithAI, { type AiPanel } from '@/components/EditWithAI';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { ago, number } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { Template, TemplateVersion } from '@/types';

type Preview = { subject: string; html: string; text: string | null } | { error: string };

interface Asset {
    id: string;
    filename: string;
    url: string;
    bytes: number;
}

type Sample = 'typical' | 'missing';

interface Props {
    template: Template;
    assets: Asset[];
    draft: TemplateVersion | null;
    versions: TemplateVersion[];
    preview: Preview | null;
    sample: Sample;
    missing: { variable: string; contacts: number }[];
    can_edit: boolean;
    can_approve: boolean;
    ai: AiPanel;
}

const sources = { ui: 'Sesame editor', mcp: 'MCP', api: 'API' };
const live = ['draft', 'preview', 'versions', 'missing', 'ai'];

export default function Show(props: Props) {
    const { template, assets, draft, versions, can_edit, can_approve, ai } = props;
    const { base } = useWorkspace();
    const path = `${base}/templates/${template.id}`;
    const [editing, setEditing] = useState(false);
    const [panel, setPanel] = useState<'versions' | 'ai'>(ai.connected ? 'versions' : 'ai');
    usePollWhile(!editing, 1500, live);
    const approved = versions.find((version) => version.id === template.approved_version_id);
    const blocked = draft?.lint.some((issue) => issue.level === 'error');
    const approve = () => router.post(`${path}/approvals`, { version_id: draft?.id }, { preserveScroll: true });

    return (
        <AppLayout title={template.name} parent={{ label: 'Templates', href: `${base}/templates` }}>
            <PageHeader
                title={template.name}
                description={`${template.kind === 'marketing' ? 'Marketing' : 'Transactional'} · send it as "${template.slug}"${approved ? ` · v${approved.number} approved` : ''}`}
                actions={
                    can_approve &&
                    draft &&
                    draft.id !== template.approved_version_id && (
                        <div className="flex flex-col items-end gap-1">
                            <Button onClick={approve} disabled={blocked}>
                                Approve v{draft.number}
                            </Button>
                            {blocked && <span className="text-[12px] text-ink-muted">Fix the errors to approve</span>}
                        </div>
                    )
                }
            />

            <div className="grid items-start gap-3 lg:grid-cols-[minmax(0,1fr)_340px]">
                <div className="flex flex-col gap-3">
                    <PreviewCard {...props} path={path} />
                    {can_edit && draft && (
                        <Editor key={draft.id} path={path} draft={draft} onDirtyChange={setEditing} />
                    )}
                </div>

                <div className="flex flex-col gap-3">
                    {draft && draft.lint.length > 0 && (
                        <Card title="Checks">
                            <ul className="m-0 flex list-none flex-col gap-2 p-0 text-[13.5px]">
                                {draft.lint.map((issue) => (
                                    <li key={issue.message} className="flex items-start gap-2">
                                        <Pill tone={issue.level === 'error' ? 'bad' : 'warn'}>{issue.level}</Pill>
                                        <span>{issue.message}</span>
                                    </li>
                                ))}
                            </ul>
                        </Card>
                    )}
                    <Card
                        flush
                        title={
                            <span className="flex rounded-lg bg-fill p-0.5">
                                <button
                                    type="button"
                                    className={on(panel === 'versions')}
                                    onClick={() => setPanel('versions')}
                                >
                                    Versions
                                </button>
                                <button type="button" className={on(panel === 'ai')} onClick={() => setPanel('ai')}>
                                    Edit with AI
                                </button>
                            </span>
                        }
                    >
                        {panel === 'ai' ? (
                            <div className="px-3.5 py-3.5">
                                <EditWithAI ai={ai} />
                            </div>
                        ) : (
                            <ul className="m-0 list-none p-0">
                                {versions.map((version) => (
                                    <li key={version.id} className="border-b border-line px-3.5 py-2.5 last:border-0">
                                        <div className="flex items-center gap-2">
                                            <b>v{version.number}</b>
                                            {version.id === template.approved_version_id && (
                                                <Pill tone="ok">Approved</Pill>
                                            )}
                                            <span className="ml-auto text-[12px] text-ink-muted">
                                                {sources[version.source]} · {ago(version.created_at)}
                                            </span>
                                        </div>
                                        <span className="block text-[12.5px] text-ink-muted">
                                            {version.author?.name}
                                            {version.author && version.note && ' · '}
                                            {version.note}
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </Card>
                    <Images assets={assets} can_edit={can_edit} />
                    {can_edit && (
                        <div>
                            <Button variant="danger" onClick={() => router.delete(path)}>
                                Delete template
                            </Button>
                        </div>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}

const tabs = ['Desktop', 'Mobile', 'Text'] as const;

const on = (active: boolean) =>
    `cursor-pointer rounded-md border-0 px-2.5 py-1 text-[12.5px] font-semibold ${active ? 'bg-surface text-ink shadow-card' : 'bg-transparent text-ink-muted'}`;

function PreviewCard({ path, draft, preview, sample, missing, can_edit }: Props & { path: string }) {
    const [tab, setTab] = useState<(typeof tabs)[number]>('Desktop');
    const shareUrl = usePage().flash.share_url;
    const choose = (next: Sample) =>
        router.get(path, next === 'typical' ? {} : { sample: next }, {
            only: ['sample', ...live],
            preserveState: true,
            preserveScroll: true,
            replace: true,
        });

    return (
        <Card
            title={draft ? `v${draft.number} · updates live` : 'Preview'}
            footer={
                draft && (
                    <div className="flex flex-wrap items-center gap-2">
                        {can_edit && (
                            <Button
                                variant="secondary"
                                onClick={() => router.post(`${path}/test-sends`, {}, { preserveScroll: true })}
                            >
                                Send test to me
                            </Button>
                        )}
                        <Button
                            variant="secondary"
                            onClick={() => router.post(`${path}/preview-shares`, {}, { preserveScroll: true })}
                        >
                            Share preview
                        </Button>
                        {shareUrl && (
                            <div className="min-w-[240px] flex-1">
                                <CopyField value={shareUrl} />
                            </div>
                        )}
                    </div>
                )
            }
        >
            <div className="flex flex-col gap-2.5">
                <div className="flex flex-wrap items-center gap-2">
                    <div className="flex rounded-lg bg-fill p-0.5">
                        {tabs.map((name) => (
                            <button key={name} type="button" className={on(tab === name)} onClick={() => setTab(name)}>
                                {name}
                            </button>
                        ))}
                    </div>
                    <div className="ml-auto flex rounded-lg bg-fill p-0.5">
                        <button type="button" className={on(sample === 'typical')} onClick={() => choose('typical')}>
                            Typical contact
                        </button>
                        <button type="button" className={on(sample === 'missing')} onClick={() => choose('missing')}>
                            Missing fields
                        </button>
                    </div>
                </div>
                {sample === 'missing' &&
                    (missing.length > 0 ? (
                        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
                            {missing.map((field) => (
                                <li key={field.variable}>
                                    <b>{number(field.contacts)}</b> subscribed{' '}
                                    {field.contacts === 1 ? 'contact has' : 'contacts have'} no{' '}
                                    <code className="font-mono">{field.variable}</code>. Ask Claude to add a fallback.
                                </li>
                            ))}
                        </ul>
                    ) : (
                        <p className="m-0 text-[13px] text-ink-muted">
                            Every subscribed contact has every field it uses.
                        </p>
                    ))}
                {preview && 'error' in preview && <p className="m-0 text-bad">{preview.error}</p>}
                {preview && 'html' in preview && (
                    <>
                        <p className="m-0 font-semibold">{preview.subject}</p>
                        {tab === 'Text' ? (
                            <pre className="m-0 max-h-[460px] overflow-auto rounded-lg border border-line bg-surface p-3 font-mono text-[12.5px] whitespace-pre-wrap">
                                {preview.text ?? 'No plain-text version. Add one in the editor, or ask Claude to.'}
                            </pre>
                        ) : (
                            <iframe
                                title="Preview"
                                sandbox=""
                                srcDoc={preview.html}
                                className={`h-[460px] rounded-lg border border-line bg-white ${tab === 'Mobile' ? 'mx-auto w-[375px] max-w-full' : 'w-full'}`}
                            />
                        )}
                    </>
                )}
            </div>
        </Card>
    );
}

function Editor({
    path,
    draft,
    onDirtyChange,
}: {
    path: string;
    draft: TemplateVersion;
    onDirtyChange: (dirty: boolean) => void;
}) {
    const form = useForm({ subject: draft.subject, html: draft.html, text: draft.text ?? '', note: '' });
    useEffect(() => onDirtyChange(form.isDirty), [form.isDirty, onDirtyChange]);
    const submit = () => form.put(path, { preserveScroll: true, onSuccess: () => form.setData('note', '') });
    const area = 'w-full rounded-lg border border-line bg-surface p-2.5 font-mono text-[12.5px] text-ink';

    return (
        <Card
            title="Edit"
            footer={
                <Button onClick={submit} disabled={form.processing || !form.isDirty}>
                    Save as a new version
                </Button>
            }
        >
            <div className="flex flex-col gap-3.5">
                <Field
                    label="Subject"
                    value={form.data.subject}
                    onChange={(event) => form.setData('subject', event.target.value)}
                    error={form.errors.subject}
                />
                <label className="flex flex-col gap-1.5">
                    <span className="text-[12.5px] font-semibold text-ink-muted">HTML</span>
                    <textarea
                        rows={14}
                        className={area}
                        value={form.data.html}
                        onChange={(event) => form.setData('html', event.target.value)}
                    />
                    {form.errors.html && <span className="text-[12.5px] text-bad">{form.errors.html}</span>}
                </label>
                <label className="flex flex-col gap-1.5">
                    <span className="text-[12.5px] font-semibold text-ink-muted">Plain text (optional)</span>
                    <textarea
                        rows={5}
                        className={area}
                        value={form.data.text}
                        onChange={(event) => form.setData('text', event.target.value)}
                    />
                </label>
                <Field
                    label="What changed (optional)"
                    value={form.data.note}
                    onChange={(event) => form.setData('note', event.target.value)}
                    hint="Shown next to the version."
                />
                <p className="m-0 text-[12.5px] text-ink-muted">
                    Use {'{{ first_name }}'}, {'{{ email }}'}, any contact attribute, and {'{{ unsubscribe_url }}'}.
                    Missing values render empty; add a fallback with {'{{ first_name | default("there") }}'}.
                </p>
            </div>
        </Card>
    );
}

function Images({ assets, can_edit }: { assets: Asset[]; can_edit: boolean }) {
    const { base } = useWorkspace();
    const upload = (image: File | undefined) =>
        image && router.post(`${base}/template-assets`, { image }, { forceFormData: true, preserveScroll: true });

    return (
        <Card title="Images" description="Upload an image, then copy its address into an <img> tag.">
            <div className="flex flex-col gap-2.5">
                {assets.map((asset) => (
                    <div key={asset.id} className="flex flex-col gap-1">
                        <span className="flex items-center gap-2 text-[12.5px]">
                            <b className="min-w-0 truncate font-semibold">{asset.filename}</b>
                            {can_edit && (
                                <button
                                    type="button"
                                    className="ml-auto cursor-pointer text-[12px] text-ink-muted hover:text-bad"
                                    onClick={() =>
                                        router.delete(`${base}/template-assets/${asset.id}`, { preserveScroll: true })
                                    }
                                >
                                    Delete
                                </button>
                            )}
                        </span>
                        <CopyField value={asset.url} />
                    </div>
                ))}
                {assets.length === 0 && <p className="m-0 text-[13px] text-ink-muted">No images yet.</p>}
                {can_edit && (
                    <input
                        type="file"
                        accept="image/png,image/jpeg,image/gif,image/webp"
                        className="text-[12.5px]"
                        onChange={(event) => upload(event.target.files?.[0])}
                    />
                )}
            </div>
        </Card>
    );
}
