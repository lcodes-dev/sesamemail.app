import { router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import Dialog from '@/components/Dialog';
import Drawer from '@/components/Drawer';
import { type AiPanel, ConnectDrawer } from '@/components/EditWithAI';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { ago, dateTime } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { ApiKey } from '@/types';

interface Connection {
    id: string;
    name: string;
    connected_by: string;
    mine: boolean;
    last_used_at: string;
}

interface Props {
    keys: ApiKey[];
    regions: { region: string; smtp_host: string; configuration_set: string | null }[];
    connections: Connection[];
    ai: AiPanel;
    can_manage: boolean;
}

export default function Show(props: Props) {
    const { keys, regions, connections, ai, can_manage } = props;
    const { base, name } = useWorkspace();
    const page = usePage();
    const query = useQuery();
    const [creating, setCreating] = useState(can_manage && query.has('create'));
    const [revoking, setRevoking] = useState<ApiKey | null>(null);
    const [connecting, setConnecting] = useState(false);
    const [revealed, setRevealed] = useState<string | null>(null);
    const created = page.flash.api_key;

    return (
        <AppLayout title="Developers">
            <PageHeader
                title="Developers"
                description={`Keys, sending setup and AI apps for ${name}, in one place.`}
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
                    description="Your apps send email through Sesame’s API with these. Shown once."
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
                    title="AI apps"
                    description="Let Claude or Codex edit templates."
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
                                            Connected by {connection.connected_by} · Templates, read and write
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
                </Card>
            </div>

            {creating && <CreateKey base={base} workspace={name} onClose={() => setCreating(false)} />}
            {created && revealed !== created && keys[0] && (
                <RevealKey apiKey={keys[0]} plaintext={created} onClose={() => setRevealed(created)} />
            )}
            {revoking && <RevokeKey base={base} apiKey={revoking} onClose={() => setRevoking(null)} />}
            {connecting && <ConnectDrawer ai={ai} onClose={() => setConnecting(false)} />}
        </AppLayout>
    );
}

function Counted({ count, children }: { count: number; children: string }) {
    return (
        <>
            {children}
            {count > 0 && (
                <span className="rounded-full bg-fill px-[7px] text-[11px] leading-[18px] font-semibold text-ink-muted">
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
                    Keys send email for {workspace} through the API. You’ll see it once, so copy it before you close
                    this.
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
                <dd className="m-0">Sending, plus lists and contacts with the Marketing add-on</dd>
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
                    Any app still using this key stops sending at once, and its sends get 401 errors.
                </li>
                <li className="flex gap-2">
                    <span className="text-bad">⚠</span>
                    This can’t be undone. To send again, create a new key and update your apps.
                </li>
            </ul>
        </Dialog>
    );
}
