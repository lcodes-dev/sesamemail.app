import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import Dialog from '@/components/Dialog';
import Drawer from '@/components/Drawer';
import { Choice, Question } from '@/components/Choice';
import { type AiPanel, ConnectDrawer } from '@/components/EditWithAI';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { ago, dateTime } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { AccessToken, ApiKey } from '@/types';

interface Endpoint {
    id: string;
    url: string;
    event_types: string[];
    enabled: boolean;
    waiting: number;
    last_code: number | null;
    last_attempt_at: string | null;
}

interface Connection {
    id: string;
    name: string;
    connected_by: string;
    mine: boolean;
    can_write: boolean;
    last_used_at: string;
}

interface Props {
    keys: ApiKey[];
    regions: { region: string; smtp_host: string; configuration_set: string | null }[];
    webhooks: Endpoint[];
    connections: Connection[];
    tokens: AccessToken[];
    ai: AiPanel;
    can_edit_templates: boolean;
    can_manage: boolean;
}

export default function Show(props: Props) {
    const { keys, regions, webhooks, connections, tokens, ai, can_edit_templates, can_manage } = props;
    const { base, name } = useWorkspace();
    const page = usePage();
    const query = useQuery();
    const [creating, setCreating] = useState(can_manage && query.has('create'));
    const [creatingToken, setCreatingToken] = useState(query.has('token'));
    const [revealedToken, setRevealedToken] = useState<string | null>(null);
    const createdToken = page.flash.access_token;
    const [revoking, setRevoking] = useState<ApiKey | null>(null);
    const [connecting, setConnecting] = useState(false);
    const [revealed, setRevealed] = useState<string | null>(null);
    const created = page.flash.api_key;
    const failing = webhooks.filter((endpoint) => endpoint.enabled && endpoint.waiting > 0).length;

    return (
        <AppLayout title="Developers">
            <PageHeader
                title="Developers"
                description={`Keys, sending setup, webhooks and AI apps for ${name}, in one place.`}
                actions={
                    <>
                        <ButtonLink href="/docs/api" variant="secondary">
                            API docs
                        </ButtonLink>
                        {can_manage && <Button onClick={() => setCreating(true)}>Create key</Button>}
                    </>
                }
            />

            <div className="grid items-start gap-3 lg:grid-cols-2">
                <Card
                    title={<Counted count={keys.length}>API keys</Counted>}
                    description="Your apps send through Sesame’s HTTP API with these. Shown once."
                    flush
                >
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Name</th>
                                <th>Key</th>
                                <th>Last used</th>
                                {can_manage && <th />}
                            </tr>
                        </thead>
                        <tbody>
                            {keys.map((key) => (
                                <tr key={key.id}>
                                    <td className="font-semibold">{key.name}</td>
                                    <td>
                                        <code className="font-mono text-[12.5px]">{keyHint(key)}</code>
                                    </td>
                                    <td className="text-ink-muted">
                                        {key.last_used_at ? ago(key.last_used_at) : 'Never'}
                                    </td>
                                    {can_manage && (
                                        <td className="w-0 text-right">
                                            <RowAction label="Revoke" onClick={() => setRevoking(key)} />
                                        </td>
                                    )}
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {keys.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No keys yet.</p>}
                </Card>

                <SendDirectly regions={regions} />

                <Card
                    title={
                        <Counted count={failing} urgent>
                            Webhooks
                        </Counted>
                    }
                    description="Sesame posts delivery, bounce and complaint events to these URLs."
                    actions={
                        can_manage && (
                            <ButtonLink href={`${base}/webhooks?add=1`} variant="secondary">
                                + Add endpoint
                            </ButtonLink>
                        )
                    }
                    flush
                >
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Endpoint</th>
                                <th>Status</th>
                                <th className="max-sm:hidden">Last attempt</th>
                            </tr>
                        </thead>
                        <tbody>
                            {webhooks.map((endpoint) => (
                                <WebhookRow key={endpoint.id} endpoint={endpoint} canRetry={can_manage} />
                            ))}
                        </tbody>
                    </table>
                    {webhooks.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No endpoints yet.</p>}
                </Card>

                <Card
                    title="AI apps and tokens"
                    description="Let Claude or Codex edit templates, and give CI a token of its own."
                    actions={
                        <Button variant="secondary" onClick={() => setConnecting(true)}>
                            + Connect Claude or Codex
                        </Button>
                    }
                    flush
                >
                    <table className="data-table">
                        <tbody>
                            {connections.map((connection) => (
                                <tr key={`${connection.id}-${connection.connected_by}`}>
                                    <td>
                                        <span className="font-semibold">{connection.name}</span>
                                        <span className="block text-[12.5px] text-ink-muted">
                                            Connected by {connection.connected_by} · Templates,{' '}
                                            {connection.can_write ? 'read and write' : 'read only'}
                                        </span>
                                    </td>
                                    <td>
                                        <Pill tone="ok">Connected</Pill>
                                    </td>
                                    <td className="text-right text-ink-muted">{ago(connection.last_used_at)}</td>
                                    <td className="w-0 text-right">
                                        {connection.mine && (
                                            <RowAction
                                                label="Disconnect"
                                                onClick={() =>
                                                    router.delete(`${base}/ai-connections/${connection.id}`, {
                                                        preserveScroll: true,
                                                    })
                                                }
                                            />
                                        )}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {connections.length === 0 && (
                        <p className="m-0 px-3.5 py-3 text-ink-muted">No AI apps connected yet.</p>
                    )}
                    <div className="flex items-center border-t border-line px-3.5 pt-2 pb-1.5 text-xs font-semibold text-ink-muted">
                        Access tokens
                        <button
                            type="button"
                            onClick={() => setCreatingToken(true)}
                            className="ml-auto cursor-pointer border-0 bg-transparent p-0 text-xs font-semibold text-ink underline"
                        >
                            New token
                        </button>
                    </div>
                    <table className="data-table">
                        <tbody>
                            {tokens.map((token) => (
                                <tr key={token.id}>
                                    <td className="font-semibold">{token.name}</td>
                                    <td>
                                        <code className="font-mono text-[12.5px]">ssm_pat_{token.public_id}…</code>
                                    </td>
                                    <td className="text-right text-ink-muted">
                                        {token.last_used_at ? ago(token.last_used_at) : 'Never'}
                                    </td>
                                    <td className="w-0 text-right">
                                        <RowAction
                                            label="Revoke"
                                            onClick={() =>
                                                router.delete(`${base}/access-tokens/${token.id}`, {
                                                    preserveScroll: true,
                                                })
                                            }
                                        />
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {tokens.length === 0 && <p className="m-0 px-3.5 pb-3 text-ink-muted">No tokens yet.</p>}
                </Card>
            </div>

            {creating && <CreateKey base={base} workspace={name} onClose={() => setCreating(false)} />}
            {created && revealed !== created && keys[0] && (
                <RevealKey apiKey={keys[0]} plaintext={created} onClose={() => setRevealed(created)} />
            )}
            {revoking && <RevokeKey base={base} apiKey={revoking} onClose={() => setRevoking(null)} />}
            {connecting && <ConnectDrawer ai={ai} onClose={() => setConnecting(false)} />}
            {creatingToken && (
                <CreateToken base={base} canEdit={can_edit_templates} onClose={() => setCreatingToken(false)} />
            )}
            {createdToken && revealedToken !== createdToken && (
                <RevealToken
                    plaintext={createdToken}
                    mcpUrl={ai.mcp_url}
                    onClose={() => setRevealedToken(createdToken)}
                />
            )}
        </AppLayout>
    );
}

function Counted({ count, urgent = false, children }: { count: number; urgent?: boolean; children: string }) {
    return (
        <>
            {children}
            {count > 0 && (
                <span
                    className={`rounded-full px-[7px] text-[11px] leading-[18px] font-semibold ${urgent ? 'bg-[#2e2025] text-[#ffd760]' : 'bg-fill text-ink-muted'}`}
                >
                    {count}
                </span>
            )}
        </>
    );
}

function RowAction({ label, onClick }: { label: string; onClick: () => void }) {
    return (
        <button
            type="button"
            className="cursor-pointer border-0 bg-transparent text-[12.5px] font-semibold text-ink-muted hover:text-bad"
            onClick={onClick}
        >
            {label}
        </button>
    );
}

function keyHint(key: ApiKey) {
    return `ssm_live_${key.public_id.slice(0, 4)}…${key.hint}`;
}

function SendDirectly({ regions }: { regions: Props['regions'] }) {
    const configurationSet = regions[0]?.configuration_set;

    return (
        <Card
            title="Send directly"
            description={
                <>
                    Over SMTP (port 587, STARTTLS) or the AWS SDK
                    {configurationSet && (
                        <>
                            , with configuration set <code className="font-mono">{configurationSet}</code>
                        </>
                    )}{' '}
                    so events still reach Sesame. <a href="/docs/api#direct-sending">More in the API docs</a>
                </>
            }
            flush
        >
            <table className="data-table">
                <thead>
                    <tr>
                        <th>Region</th>
                        <th>SMTP host</th>
                    </tr>
                </thead>
                <tbody>
                    {regions.map((region) => (
                        <tr key={region.region}>
                            <td className="font-mono text-[12.5px]">{region.region}</td>
                            <td className="font-mono text-[12.5px]">{region.smtp_host}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
            <p className="m-0 border-t border-line px-3.5 py-2.5 text-[12.5px] text-ink-muted">
                {regions.length === 0
                    ? 'No region has finished setting up yet.'
                    : 'SMTP credentials and SDK access come from IAM in your AWS account.'}
            </p>
        </Card>
    );
}

function WebhookRow({ endpoint, canRetry }: { endpoint: Endpoint; canRetry: boolean }) {
    const { base } = useWorkspace();
    const failing = endpoint.enabled && endpoint.waiting > 0;
    const retry = () => router.post(`${base}/webhooks/${endpoint.id}/retries`, {}, { preserveScroll: true });

    return (
        <tr>
            <td>
                <Link href={`${base}/webhooks`} className="font-mono text-[12.5px] break-all text-ink">
                    {endpoint.url.replace(/^https?:\/\//, '')}
                </Link>
                {failing ? (
                    <span className="block text-[12.5px] text-bad">
                        {endpoint.last_code ? `HTTP ${endpoint.last_code}` : 'No response'} · {endpoint.waiting}{' '}
                        {endpoint.waiting === 1 ? 'delivery' : 'deliveries'} waiting
                        {canRetry && (
                            <>
                                {' · '}
                                <button
                                    type="button"
                                    onClick={retry}
                                    className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-bad underline"
                                >
                                    Retry
                                </button>
                            </>
                        )}
                    </span>
                ) : (
                    <span className="block text-[12.5px] text-ink-muted">{endpoint.event_types.join(', ')}</span>
                )}
            </td>
            <td>
                {!endpoint.enabled ? (
                    <Pill tone="neutral">Off</Pill>
                ) : failing ? (
                    <Pill tone="bad">Failing</Pill>
                ) : (
                    <Pill tone="ok">Healthy</Pill>
                )}
            </td>
            <td className="text-ink-muted max-sm:hidden">
                {endpoint.last_attempt_at ? dateTime(endpoint.last_attempt_at) : '—'}
            </td>
        </tr>
    );
}

function CreateKey({ base, workspace, onClose }: { base: string; workspace: string; onClose: () => void }) {
    const form = useForm({ name: '' });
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
                <Field
                    label="Name"
                    placeholder="Billing service"
                    autoFocus
                    value={form.data.name}
                    onChange={(event) => form.setData('name', event.target.value)}
                    error={form.errors.name}
                    hint="So you know which app uses it, like “Production app”."
                />
                <p className="m-0 rounded-[10px] bg-warn-bg px-3 py-2.5 text-[13px] text-ink">
                    Keys can use the whole API for {workspace}. You’ll see it once, so copy it before you close this.
                </p>
            </form>
        </Drawer>
    );
}

function RevealKey({ apiKey, plaintext, onClose }: { apiKey: ApiKey; plaintext: string; onClose: () => void }) {
    const { user } = usePage().props;

    return (
        <Drawer title="New API key" onClose={onClose} footer={<Button onClick={onClose}>Done</Button>}>
            <div>
                <h2 className="m-0 font-display text-[20px] font-bold">✓ {apiKey.name} is ready</h2>
                <p className="mt-1 mb-0 text-ink-muted">Copy the key into your app’s secrets now.</p>
            </div>
            <CopyField value={plaintext} />
            <p className="m-0 rounded-[10px] bg-warn-bg px-3 py-2.5 text-[13px] text-ink">
                <b>This is the only time you’ll see this key.</b> Once you close this, Sesame can’t show it again. If
                you lose it, create a new one.
            </p>
            <dl className="m-0 grid grid-cols-[110px_1fr] gap-y-2 text-[13px]">
                <dt className="text-ink-muted">Name</dt>
                <dd className="m-0 font-semibold">{apiKey.name}</dd>
                <dt className="text-ink-muted">Access</dt>
                <dd className="m-0">Whole API</dd>
                <dt className="text-ink-muted">Created</dt>
                <dd className="m-0">
                    {dateTime(apiKey.created_at)}
                    {user && ` by ${user.name}`}
                </dd>
            </dl>
        </Drawer>
    );
}

function RevokeKey({ base, apiKey, onClose }: { base: string; apiKey: ApiKey; onClose: () => void }) {
    const [processing, setProcessing] = useState(false);
    const revoke = () =>
        router.delete(`${base}/api-keys/${apiKey.id}`, {
            preserveScroll: true,
            onStart: () => setProcessing(true),
            onFinish: onClose,
        });

    return (
        <Dialog
            title={`Revoke “${apiKey.name}”?`}
            lead="The key stops working the moment you revoke it."
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <button
                        type="button"
                        onClick={revoke}
                        disabled={processing}
                        className="inline-flex h-9 cursor-pointer items-center rounded-control border-0 bg-bad px-3.5 text-[13.5px] font-semibold text-white disabled:opacity-45"
                    >
                        Revoke key
                    </button>
                </>
            }
        >
            <div className="flex items-center gap-2.5 rounded-[10px] border border-line bg-subtle px-3 py-2.5 text-[13px]">
                <b>{apiKey.name}</b>
                <code className="font-mono text-xs text-ink-muted">{keyHint(apiKey)}</code>
                <span className="ml-auto text-xs text-ink-muted">
                    {apiKey.last_used_at ? `Last used ${ago(apiKey.last_used_at)}` : 'Never used'}
                </span>
            </div>
            <ul className="m-0 flex list-none flex-col gap-2 p-0 text-[13px]">
                <li className="flex gap-2">
                    <span className="text-bad">⊘</span>
                    Any app still using this key stops sending at once, and its API calls get 401 errors.
                </li>
                <li className="flex gap-2">
                    <span className="text-bad">⚠</span>
                    This can’t be undone. To send again, create a new key and update your apps.
                </li>
            </ul>
        </Dialog>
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
