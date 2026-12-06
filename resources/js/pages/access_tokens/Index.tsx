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
import type { AccessToken } from '@/types';

interface Props {
    tokens: AccessToken[];
    mcp_url: string;
    can_edit: boolean;
}

export default function Index({ tokens, mcp_url, can_edit }: Props) {
    const { base } = useWorkspace();
    const page = usePage();
    const [creating, setCreating] = useState(new URLSearchParams(page.url.split('?')[1]).has('create'));
    const [revealed, setRevealed] = useState<string | null>(null);
    const created = page.flash.access_token;

    return (
        <AppLayout title="Access tokens" parent={{ label: 'Developers', href: `${base}/developers` }}>
            <PageHeader
                title="Access tokens"
                description="Let Claude Code, Codex or a script edit your templates over MCP. Tokens act as you and are shown once."
                actions={<Button onClick={() => setCreating(true)}>Create token</Button>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Name</th>
                            <th>Token</th>
                            <th className="max-sm:hidden">Access</th>
                            <th>Last used</th>
                            <th />
                        </tr>
                    </thead>
                    <tbody>
                        {tokens.map((token) => (
                            <tr key={token.id}>
                                <td className="font-semibold">{token.name}</td>
                                <td>
                                    <code className="font-mono text-[12.5px]">
                                        ssm_pat_{token.public_id}…{token.hint}
                                    </code>
                                </td>
                                <td className="text-ink-muted max-sm:hidden">
                                    {token.abilities.includes('templates:write') ? 'Edit templates' : 'Read templates'}
                                    {token.workspace_id === null && ' · all workspaces'}
                                </td>
                                <td className="text-ink-muted">
                                    {token.last_used_at ? dateTime(token.last_used_at) : 'Never'}
                                </td>
                                <td className="text-right">
                                    <button
                                        type="button"
                                        className="cursor-pointer border-0 bg-transparent text-[12.5px] font-semibold text-ink-muted hover:text-bad"
                                        onClick={() =>
                                            router.delete(`${base}/access-tokens/${token.id}`, { preserveScroll: true })
                                        }
                                    >
                                        Revoke
                                    </button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {tokens.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No tokens yet.</p>}
            </Card>

            {creating && <CreateToken base={base} canEdit={can_edit} onClose={() => setCreating(false)} />}
            {created && revealed !== created && (
                <RevealToken plaintext={created} mcpUrl={mcp_url} onClose={() => setRevealed(created)} />
            )}
        </AppLayout>
    );
}

function CreateToken({ base, canEdit, onClose }: { base: string; canEdit: boolean; onClose: () => void }) {
    const form = useForm({ name: '', this_workspace_only: true, can_edit: canEdit });
    const submit = () => form.post(`${base}/access-tokens`, { onSuccess: onClose });

    return (
        <Drawer
            title="New access token"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Create token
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
                <Question title="Name the token" lead="Where you'll use it, so you can spot it later." />
                <Field
                    label="Name"
                    placeholder="Claude Code on my laptop"
                    autoFocus
                    value={form.data.name}
                    onChange={(event) => form.setData('name', event.target.value)}
                    error={form.errors.name}
                />
                <div className="grid gap-2">
                    <Choice
                        selected={form.data.this_workspace_only}
                        onSelect={() => form.setData('this_workspace_only', true)}
                        title="This workspace only (recommended)"
                        detail="The token sees nothing else you belong to."
                    />
                    <Choice
                        selected={!form.data.this_workspace_only}
                        onSelect={() => form.setData('this_workspace_only', false)}
                        title="All my workspaces"
                        detail="Handy when one harness works on several."
                    />
                </div>
                {canEdit && (
                    <div className="grid gap-2">
                        <Choice
                            selected={form.data.can_edit}
                            onSelect={() => form.setData('can_edit', true)}
                            title="Create and edit templates"
                            detail="Every save is a new version. It can't approve or send."
                        />
                        <Choice
                            selected={!form.data.can_edit}
                            onSelect={() => form.setData('can_edit', false)}
                            title="Read templates only"
                            detail="Look and preview, change nothing."
                        />
                    </div>
                )}
            </form>
        </Drawer>
    );
}

function RevealToken({ plaintext, mcpUrl, onClose }: { plaintext: string; mcpUrl: string; onClose: () => void }) {
    const claude = `claude mcp add --transport http sesame ${mcpUrl} --header "Authorization: Bearer ${plaintext}"`;

    return (
        <Drawer title="New access token" onClose={onClose} footer={<Button onClick={onClose}>Done</Button>}>
            <Question title="Copy your token now." lead="It won’t be shown again." />
            <CopyField value={plaintext} />
            <p className="m-0 text-[12.5px] font-semibold text-ink-muted">Add it to Claude Code</p>
            <CopyField value={claude} />
        </Drawer>
    );
}
