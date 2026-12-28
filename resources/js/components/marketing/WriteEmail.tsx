import { router, useHttp } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';
import { createPortal } from 'react-dom';

import Button from '@/components/ui/Button';
import Drawer from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import RadioCards from '@/components/ui/RadioCards';
import RichText from '@/components/ui/RichText';
import Tabs from '@/components/ui/Tabs';
import { useToast } from '@/components/ui/Toast';
import { useWorkspace } from '@/lib/hooks';
import type { ApprovedEmail } from '@/types';

interface Props {
    /** What the email is called, such as "Welcome email". Its subject when left out. */
    name?: string;
    kind: 'marketing' | 'transactional';
    from: string;
    /** The email to change, or null to write a new one. */
    editing?: string | null;
    /** Emails to pick from instead of writing one. */
    templates?: ApprovedEmail[];
    onUse: (versionId: string) => void;
    onClose: () => void;
}

/** Writes an email where it's needed. Saving makes a template of it, approved and in use at once. */
export default function WriteEmail(props: Props) {
    return createPortal(<Panel {...props} />, document.body);
}

type Loaded = { subject: string; html: string | null };

function Panel({ name, kind, from, editing = null, templates = [], onUse, onClose }: Props) {
    const { base } = useWorkspace();
    const http = useHttp<Record<string, never>, Loaded>({});
    const [loaded, setLoaded] = useState<Loaded | null>(editing ? null : { subject: '', html: '' });
    const [way, setWay] = useState<'write' | 'pick'>('write');
    const [picked, setPicked] = useState(editing ?? templates[0]?.version_id ?? '');
    const load = useEffectEvent(() => {
        http.get(`${base}/emails/${editing}`, {
            onSuccess: (email) => {
                setLoaded(email);
                setWay(email.html === null ? 'pick' : 'write');
            },
        }).catch(() => undefined);
    });
    useEffect(() => {
        if (editing) {
            load();
        }
    }, [editing]);

    const tabs = templates.length > 0 && (
        <Tabs fullWidth options={{ write: 'Write it', pick: 'Use a template' }} value={way} onChange={setWay} />
    );
    const title = name || (editing ? 'Edit email' : 'New email');

    if (!loaded) {
        return <Drawer title={title} onClose={onClose} />;
    }
    if (way === 'pick') {
        const template = templates.find((email) => email.version_id === picked);

        return (
            <Drawer
                title={title}
                onClose={onClose}
                footer={
                    <>
                        <Button variant="secondary" onClick={onClose}>
                            Cancel
                        </Button>
                        <Button disabled={!template} onClick={() => onUse(picked)}>
                            Use this email
                        </Button>
                    </>
                }
            >
                {tabs}
                <RadioCards
                    name="template"
                    value={picked}
                    onChange={setPicked}
                    options={templates.map((email) => ({
                        value: email.version_id,
                        title: email.template,
                        description: email.subject,
                    }))}
                />
                {template && (
                    <a
                        href={`${base}/templates/${template.template_id}`}
                        target="_blank"
                        rel="noreferrer"
                        className="self-start text-ui font-semibold text-ink"
                    >
                        Open {template.template} in Templates
                    </a>
                )}
            </Drawer>
        );
    }

    return (
        <Writer
            title={title}
            tabs={tabs}
            name={name}
            kind={kind}
            from={from}
            editing={loaded.html === null ? null : editing}
            start={{ subject: loaded.subject, html: loaded.html ?? '' }}
            onUse={onUse}
            onClose={onClose}
        />
    );
}

function Writer({
    title,
    tabs,
    name,
    kind,
    from,
    editing,
    start,
    onUse,
    onClose,
}: Pick<Props, 'name' | 'kind' | 'from' | 'onUse' | 'onClose'> & {
    title: string;
    tabs: React.ReactNode;
    editing: string | null;
    start: { subject: string; html: string };
}) {
    const { base } = useWorkspace();
    const toast = useToast();
    const [subject, setSubject] = useState(start.subject);
    /** Null until something is typed: what it started with is saved already. */
    const [markdown, setMarkdown] = useState<string | null>(editing ? null : '');
    const [problems, setProblems] = useState<Partial<Record<string, string>>>({});
    const [saving, setSaving] = useState(false);
    const preview = usePreview({ subject, markdown: markdown ?? '', kind }, markdown !== null);

    const save = () => {
        if (editing && markdown === null && subject === start.subject) {
            onClose();
            return;
        }
        const email = { name: name ?? '', kind, subject, markdown: markdown ?? '' };
        const options = {
            preserveScroll: true,
            preserveState: true,
            onStart: () => setSaving(true),
            onFinish: () => setSaving(false),
            onError: setProblems,
            onFlash: ({ email_version_id }: { email_version_id?: string }) =>
                email_version_id && onUse(email_version_id),
        };
        if (editing) {
            router.put(`${base}/emails/${editing}`, email, options);
        } else {
            router.post(`${base}/emails`, email, options);
        }
    };

    return (
        <Drawer
            title={title}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button disabled={saving} onClick={save}>
                        Save and use
                    </Button>
                </>
            }
        >
            {tabs}
            <Field
                label="Subject"
                autoFocus
                value={subject}
                maxLength={998}
                onChange={(event) => setSubject(event.target.value)}
                error={problems.subject}
            />
            <div className="flex flex-col gap-1.5">
                <span className="text-ui font-semibold text-ink-muted">Message</span>
                <RichText
                    label="Message"
                    html={start.html}
                    onChange={setMarkdown}
                    onUpload={(image, insert) =>
                        router.post(
                            `${base}/template-assets`,
                            { image, quiet: true },
                            {
                                forceFormData: true,
                                preserveScroll: true,
                                preserveState: true,
                                onError: (errors) => toast(errors.image),
                                onFlash: ({ image_url }) => image_url && insert(image_url),
                            },
                        )
                    }
                />
                {problems.markdown && <span className="text-xs text-bad">{problems.markdown}</span>}
            </div>
            {preview && (
                <div className="flex flex-col gap-1.5">
                    <span className="text-ui font-semibold text-ink-muted">What people will see</span>
                    {'error' in preview ? (
                        <span className="text-ui text-bad">{preview.error}</span>
                    ) : (
                        <div className="overflow-hidden rounded-card border border-line bg-[#fffcf8] text-[#2b1a14]">
                            <div className="border-b border-[#e9e0d5] px-4 py-3">
                                <b className="block text-sm">{preview.subject}</b>
                                <span className="text-ui text-[#7c6a5e]">{from}</span>
                            </div>
                            <iframe
                                title="Preview"
                                sandbox=""
                                srcDoc={preview.html}
                                className="block h-[320px] w-full border-0 bg-white"
                            />
                        </div>
                    )}
                </div>
            )}
        </Drawer>
    );
}

type Preview = { subject: string; html: string } | { error: string };

/** Shows what's being written half a second after the last key. */
function usePreview(email: { subject: string; markdown: string; kind: string }, active: boolean) {
    const { base } = useWorkspace();
    const http = useHttp<Record<string, never>, Preview>({});
    const [preview, setPreview] = useState<Preview | null>(null);
    const key = active && email.markdown !== '' ? JSON.stringify(email) : '';
    const refresh = useEffectEvent(() => {
        http.transform(() => email);
        http.post(`${base}/email-previews`, { onSuccess: setPreview }).catch(() => undefined);
    });

    useEffect(() => {
        if (key === '') {
            return;
        }
        const timer = setTimeout(refresh, 500);

        return () => clearTimeout(timer);
    }, [key]);

    return key === '' ? null : preview;
}
