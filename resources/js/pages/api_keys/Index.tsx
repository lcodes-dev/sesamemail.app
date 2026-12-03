import { router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Choice, Question } from '@/components/Choice';
import CopyField from '@/components/CopyField';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import AppLayout from '@/layouts/AppLayout';
import { dateTime } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { ApiKey } from '@/types';

interface Props {
    keys: ApiKey[];
    send_url: string;
    can_manage: boolean;
}

const scopes: { scope: ApiKey['scope']; title: string; detail: string }[] = [
    { scope: 'send', title: 'Send only (recommended)', detail: 'Can send email and nothing else.' },
    { scope: 'read', title: 'Read only', detail: 'Can read messages, events and domains, but not send.' },
    { scope: 'full', title: 'Full access', detail: 'Can send and read everything this workspace has.' },
];

export default function Index({ keys, send_url, can_manage }: Props) {
    const { base } = useWorkspace();
    const page = usePage();
    const requested = new URLSearchParams(page.url.split('?')[1]).has('create');
    const [creating, setCreating] = useState(can_manage && requested);
    const [revealed, setRevealed] = useState<string | null>(null);
    const created = page.flash.api_key;

    return (
        <AppLayout title="API keys">
            <PageHeader
                title="API keys"
                description={
                    <>
                        Your apps send through Sesame’s HTTP API with these. Keys are shown once.{' '}
                        <a href="/docs/api">Read the API docs</a>
                    </>
                }
                actions={can_manage && <Button onClick={() => setCreating(true)}>Create key</Button>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Name</th>
                            <th>Key</th>
                            <th className="max-sm:hidden">Access</th>
                            <th>Last used</th>
                            {can_manage && <th />}
                        </tr>
                    </thead>
                    <tbody>
                        {keys.map((key) => (
                            <tr key={key.id}>
                                <td className="font-semibold">{key.name}</td>
                                <td>
                                    <code className="font-mono text-[12.5px]">
                                        ssm_live_{key.public_id}…{key.hint}
                                    </code>
                                </td>
                                <td className="text-ink-muted capitalize max-sm:hidden">{key.scope}</td>
                                <td className="text-ink-muted">
                                    {key.last_used_at ? dateTime(key.last_used_at) : 'Never'}
                                </td>
                                {can_manage && (
                                    <td className="text-right">
                                        <button
                                            type="button"
                                            className="cursor-pointer border-0 bg-transparent text-[12.5px] font-semibold text-ink-muted hover:text-bad"
                                            onClick={() =>
                                                router.delete(`${base}/api-keys/${key.id}`, { preserveScroll: true })
                                            }
                                        >
                                            Revoke
                                        </button>
                                    </td>
                                )}
                            </tr>
                        ))}
                    </tbody>
                </table>
                {keys.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No keys yet.</p>}
            </Card>

            {creating && <CreateKey base={base} onClose={() => setCreating(false)} />}
            {created && revealed !== created && (
                <RevealKey plaintext={created} sendUrl={send_url} onClose={() => setRevealed(created)} />
            )}
        </AppLayout>
    );
}

function CreateKey({ base, onClose }: { base: string; onClose: () => void }) {
    const form = useForm({ name: '', scope: 'send' as ApiKey['scope'] });
    const [advanced, setAdvanced] = useState(false);
    const submit = () => form.post(`${base}/api-keys`, { onSuccess: onClose });

    return (
        <Drawer
            title="New API key"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Create key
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
                <Question title="Name the key" lead="So you can spot it later. By default a key can only send email." />
                <Field
                    label="Name"
                    placeholder="Billing service"
                    autoFocus
                    value={form.data.name}
                    onChange={(event) => form.setData('name', event.target.value)}
                    error={form.errors.name}
                />
                {advanced ? (
                    <div className="grid gap-2">
                        {scopes.map((option) => (
                            <Choice
                                key={option.scope}
                                selected={form.data.scope === option.scope}
                                onSelect={() => form.setData('scope', option.scope)}
                                title={option.title}
                                detail={option.detail}
                            />
                        ))}
                    </div>
                ) : (
                    <button
                        type="button"
                        onClick={() => setAdvanced(true)}
                        className="self-start border-0 bg-transparent p-0 text-[13px] font-semibold text-accent"
                    >
                        Advanced: change what the key can do
                    </button>
                )}
            </form>
        </Drawer>
    );
}

function RevealKey({ plaintext, sendUrl, onClose }: { plaintext: string; sendUrl: string; onClose: () => void }) {
    const curl = [
        `curl ${sendUrl} \\`,
        `  -H "Authorization: Bearer ${plaintext}" \\`,
        `  -H "Content-Type: application/json" \\`,
        `  -d '{"from":"hello@yourdomain.com","to":["you@example.com"],"subject":"Hi","text":"Hello"}'`,
    ].join('\n');

    return (
        <Drawer title="New API key" onClose={onClose} footer={<Button onClick={onClose}>Done</Button>}>
            <Question title="Copy your key now." lead="It won’t be shown again." />
            <CopyField value={plaintext} />
            <p className="m-0 text-[12.5px] font-semibold text-ink-muted">Try it</p>
            <pre className="m-0 overflow-x-auto rounded-[10px] bg-panel px-3 py-2.5 font-mono text-xs leading-relaxed text-panel-ink">
                {curl}
            </pre>
        </Drawer>
    );
}
