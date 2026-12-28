import { router, useForm, useHttp, usePage } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import EmailLayoutCard, { type EmailLayout } from '@/components/EmailLayoutCard';
import CopyField from '@/components/ui/CopyField';
import EditWithAI, { type AiPanel } from '@/components/EditWithAI';
import Field, { TextareaField } from '@/components/ui/Field';
import Info from '@/components/ui/Info';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import { RowAction } from '@/components/ui/primitives';
import Tabs from '@/components/ui/Tabs';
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
    layout: EmailLayout;
    draft: TemplateVersion | null;
    versions: TemplateVersion[];
    preview: Preview | null;
    sample: Sample;
    missing: { variable: string; contacts: number }[];
    ai: AiPanel;
}

const sources: Record<TemplateVersion['source'], string> = { ui: 'Sesame editor', mcp: 'MCP' };

function source(version: TemplateVersion) {
    const app = version.token?.oauth_client?.name ?? version.token?.name;

    return app ? `${app} · ${sources[version.source]}` : sources[version.source];
}
const live = ['draft', 'preview', 'versions', 'missing', 'ai'];

export default function Show(props: Props) {
    const { template, assets, layout, draft, versions, ai } = props;
    const { base } = useWorkspace();
    const path = `${base}/templates/${template.id}`;
    const [editing, setEditing] = useState(false);
    const [writing, setWriting] = useState<Preview | null>(null);
    const [panel, setPanel] = useState<'versions' | 'ai'>(ai.connected ? 'versions' : 'ai');
    usePollWhile(Boolean(ai.connected) && !editing, 1500, live);
    const approved = versions.find((version) => version.id === template.approved_version_id);
    const blocked = draft?.lint.some((issue) => issue.level === 'error');
    const approve = () => router.post(`${path}/approvals`, { version_id: draft?.id }, { preserveScroll: true });

    return (
        <AppLayout title={template.name} parent={{ label: 'Templates', href: `${base}/templates` }}>
            <PageHeader
                title={template.name}
                description={`${template.kind === 'marketing' ? 'Marketing' : 'Transactional'} · send it as "${template.slug}"${approved ? ` · v${approved.number} approved` : ''}`}
                actions={
                    draft &&
                    draft.id !== template.approved_version_id && (
                        <div className="flex flex-col items-end gap-1">
                            <Button onClick={approve} disabled={blocked}>
                                Approve v{draft.number}
                            </Button>
                            {blocked && <span className="text-xs text-ink-muted">Fix the errors to approve</span>}
                        </div>
                    )
                }
            />

            <div className="grid items-start gap-3 lg:grid-cols-[minmax(0,1fr)_340px]">
                <div className="flex flex-col gap-3">
                    <PreviewCard {...props} preview={writing ?? props.preview} path={path} />
                    {draft && (
                        <Editor
                            key={draft.id}
                            path={path}
                            draft={draft}
                            onDirtyChange={setEditing}
                            onPreview={setWriting}
                        />
                    )}
                </div>

                <div className="flex flex-col gap-3">
                    {draft && draft.lint.length > 0 && (
                        <Card title="Checks">
                            <ul className="m-0 flex list-none flex-col gap-2 p-0 text-ui">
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
                            <Tabs
                                options={{ versions: 'Versions', ai: 'Edit with AI' }}
                                value={panel}
                                onChange={setPanel}
                            />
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
                                            <span className="ml-auto text-xs text-ink-muted">
                                                {source(version)} · {ago(version.created_at)}
                                            </span>
                                        </div>
                                        <span className="block text-ui text-ink-muted">
                                            {version.author?.name}
                                            {version.author && version.note && ' · '}
                                            {version.note}
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </Card>
                    {template.format === 'markdown' && <EmailLayoutCard layout={layout} assets={assets} />}
                    <Images assets={assets} markdown={template.format === 'markdown'} />
                    <div>
                        <Button variant="danger" onClick={() => router.delete(path)}>
                            Delete template
                        </Button>
                    </div>
                </div>
            </div>
        </AppLayout>
    );
}

const tabs = ['Desktop', 'Mobile', 'Text'] as const;

function PreviewCard({ path, draft, preview, sample, missing }: Props & { path: string }) {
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
                        <Button
                            variant="secondary"
                            onClick={() => router.post(`${path}/test-sends`, {}, { preserveScroll: true })}
                        >
                            Send test to me
                        </Button>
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
                    <Tabs options={tabs} value={tab} onChange={setTab} />
                    <span className="ml-auto">
                        <Tabs
                            options={{ typical: 'Typical contact', missing: 'Missing fields' }}
                            value={sample}
                            onChange={choose}
                        />
                    </span>
                </div>
                {sample === 'missing' &&
                    (missing.length > 0 ? (
                        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-ui">
                            {missing.map((field) => (
                                <li key={field.variable}>
                                    <b>{number(field.contacts)}</b> subscribed{' '}
                                    {field.contacts === 1 ? 'contact has' : 'contacts have'} no{' '}
                                    <code className="font-mono">{field.variable}</code>. Ask Claude to add a fallback.
                                </li>
                            ))}
                        </ul>
                    ) : (
                        <p className="m-0 text-ui text-ink-muted">Every subscribed contact has every field it uses.</p>
                    ))}
                {preview && 'error' in preview && <p className="m-0 text-bad">{preview.error}</p>}
                {preview && 'html' in preview && (
                    <>
                        <p className="m-0 font-semibold">{preview.subject}</p>
                        {tab === 'Text' ? (
                            <pre className="m-0 max-h-[460px] overflow-auto rounded-lg border border-line bg-surface p-3 font-mono text-ui whitespace-pre-wrap">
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
    onPreview,
}: {
    path: string;
    draft: TemplateVersion;
    onDirtyChange: (dirty: boolean) => void;
    onPreview: (preview: Preview | null) => void;
}) {
    const form = useForm({
        subject: draft.subject,
        html: draft.html,
        markdown: draft.markdown,
        text: draft.text ?? '',
        note: '',
    });
    const { subject, markdown } = form.data;
    useLivePreview(path, form.isDirty && markdown !== null ? { subject, markdown } : null, onPreview);
    useEffect(() => onDirtyChange(form.isDirty), [form.isDirty, onDirtyChange]);
    const submit = () => form.put(path, { preserveScroll: true, onSuccess: () => form.setData('note', '') });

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
                {markdown === null ? (
                    <TextareaField
                        label="HTML"
                        mono
                        rows={14}
                        value={form.data.html}
                        onChange={(event) => form.setData('html', event.target.value)}
                        error={form.errors.html}
                    />
                ) : (
                    <TextareaField
                        label={
                            <span className="flex items-center gap-1">
                                Text
                                <Info label="Markdown">
                                    <MarkdownHelp />
                                </Info>
                            </span>
                        }
                        mono
                        rows={16}
                        value={markdown}
                        onChange={(event) => form.setData('markdown', event.target.value)}
                        error={form.errors.markdown}
                    />
                )}
                <TextareaField
                    label="Plain text (optional)"
                    mono
                    rows={5}
                    value={form.data.text}
                    onChange={(event) => form.setData('text', event.target.value)}
                />
                <Field
                    label="What changed (optional)"
                    value={form.data.note}
                    onChange={(event) => form.setData('note', event.target.value)}
                    hint="Shown next to the version."
                />
                <p className="m-0 text-ui text-ink-muted">
                    Use {'{{ first_name }}'}, {'{{ email }}'}
                    {markdown === null ? (
                        <>, any contact attribute, and {'{{ unsubscribe_url }}'}</>
                    ) : (
                        ' and any contact attribute'
                    )}
                    . Missing values render empty; add a fallback with {'{{ first_name | default("there") }}'}.
                </p>
            </div>
        </Card>
    );
}

function MarkdownHelp() {
    return (
        <span className="flex flex-col gap-1 font-mono text-xs">
            <span># Heading</span>
            <span>**bold** and *italic*</span>
            <span>[link](https://…)</span>
            <span>{'[Button]{.button}(https://…)'}</span>
            <span>![what it shows](https://…)</span>
            <span>- a list</span>
            <span>&gt; a quote</span>
            <span>---</span>
        </span>
    );
}

/** Shows what's being written half a second after the last key. */
function useLivePreview(
    path: string,
    writing: { subject: string; markdown: string } | null,
    onPreview: (preview: Preview | null) => void,
) {
    const http = useHttp<{ subject: string; markdown: string }, Preview>({ subject: '', markdown: '' });
    const key = writing && JSON.stringify(writing);
    const refresh = useEffectEvent(() => {
        if (!writing) {
            onPreview(null);
            return;
        }
        http.transform(() => writing);
        http.post(`${path}/markdown-previews`, { onSuccess: onPreview }).catch(() => undefined);
    });

    useEffect(() => {
        const timer = setTimeout(refresh, key === null ? 0 : 500);

        return () => clearTimeout(timer);
    }, [key]);
}

function Images({ assets, markdown }: { assets: Asset[]; markdown: boolean }) {
    const { base } = useWorkspace();
    const upload = (image: File | undefined) =>
        image && router.post(`${base}/template-assets`, { image }, { forceFormData: true, preserveScroll: true });

    return (
        <Card
            title="Images"
            description={`Upload an image, then copy its address into ${markdown ? '![what it shows](address)' : 'an <img> tag'}.`}
        >
            <div className="flex flex-col gap-2.5">
                {assets.map((asset) => (
                    <div key={asset.id} className="flex flex-col gap-1">
                        <span className="flex items-center gap-2 text-ui">
                            <b className="min-w-0 truncate font-semibold">{asset.filename}</b>
                            <RowAction
                                label="Delete"
                                className="ml-auto text-xs"
                                onClick={() =>
                                    router.delete(`${base}/template-assets/${asset.id}`, { preserveScroll: true })
                                }
                            />
                        </span>
                        <CopyField value={asset.url} />
                    </div>
                ))}
                {assets.length === 0 && <p className="m-0 text-ui text-ink-muted">No images yet.</p>}
                <input
                    type="file"
                    accept="image/png,image/jpeg,image/gif,image/webp"
                    className="text-ui"
                    onChange={(event) => upload(event.target.files?.[0])}
                />
            </div>
        </Card>
    );
}
