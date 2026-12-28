import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import { Counted, RowAction } from '@/components/ui/primitives';
import Dialog from '@/components/ui/Dialog';
import Drawer, { FormDrawer } from '@/components/ui/Drawer';
import WebhooksCard, { EndpointDrawer } from '@/components/developers/Webhooks';
import SettingRow, { SettingRows } from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { type AiPanel, ConnectDrawer } from '@/components/EditWithAI';
import Field, { CheckboxField } from '@/components/ui/Field';
import KeyValueList from '@/components/ui/KeyValueList';
import Notice from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { ago, dateTime, keyHint } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { ApiKey, WebhookEndpoint } from '@/types';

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
    mailgun_url: string;
    ai: AiPanel;
    webhooks: WebhookEndpoint[];
    types: string[];
}

export default function Show(props: Props) {
    const { keys, regions, connections, mailgun_url, ai, webhooks, types } = props;
    const { base, name } = useWorkspace();
    const page = usePage();
    const query = useQuery();
    const [creating, setCreating] = useState(query.has('create'));
    const [revoking, setRevoking] = useState<ApiKey | null>(null);
    const [adding, setAdding] = useState(false);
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
                        <Button onClick={() => setCreating(true)}>Create key</Button>
                    </>
                }
            />

            <div className="grid items-start gap-3 lg:grid-cols-2">
                <Card
                    title={
                        <Counted count={keys.length} tone="neutral">
                            API keys
                        </Counted>
                    }
                    description="Your apps send email through Sesame’s API with these. Shown once."
                    flush
                >
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Name</th>
                                <th>Key</th>
                                <th>Access</th>
                                <th>Last used</th>
                                <th />
                            </tr>
                        </thead>
                        <tbody>
                            {keys.map((key) => (
                                <tr key={key.id}>
                                    <td className="font-semibold">{key.name}</td>
                                    <td>
                                        <code className="font-mono text-ui">{keyHint(key)}</code>
                                    </td>
                                    <td className="text-ink-muted">{accessOf(key.scopes)}</td>
                                    <td className="text-ink-muted">
                                        {key.last_used_at ? ago(key.last_used_at) : 'Never'}
                                    </td>
                                    <td className="w-0 text-right">
                                        <RowAction label="Revoke" onClick={() => setRevoking(key)} />
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {keys.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No keys yet.</p>}
                </Card>

                <WebhooksCard endpoints={webhooks} types={types} onAdd={() => setAdding(true)} />

                <OtherWays regions={regions} url={mailgun_url} />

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
                                        <span className="block text-ui text-ink-muted">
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
            {adding && <EndpointDrawer types={types} onClose={() => setAdding(false)} />}
            {connecting && <ConnectDrawer ai={ai} onClose={() => setConnecting(false)} />}
        </AppLayout>
    );
}

const scopes = ['send', 'marketing', 'webhooks:manage', 'events:write', 'stats:read'];

function accessOf(granted: string[]) {
    return granted.includes('*') ? 'Everything' : granted.map(label).join(', ');
}

function OtherWays({ regions, url }: { regions: Props['regions']; url: string }) {
    const configurationSet = regions[0]?.configuration_set;

    return (
        <Card
            title="Other ways to send"
            description={
                <>
                    Over SMTP (port 587, STARTTLS) or the AWS SDK
                    {configurationSet && (
                        <>
                            , with configuration set <code className="font-mono">{configurationSet}</code>
                        </>
                    )}{' '}
                    so events still reach Sesame. <Link href="/docs/api#direct-sending">More in the API docs</Link>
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
                            <td className="font-mono text-ui">{region.region}</td>
                            <td className="font-mono text-ui">{region.smtp_host}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-line px-3.5 py-2.5 text-ui">
                <b className="font-semibold">Mailgun-compatible</b>
                <div className="min-w-0 flex-1">
                    <CopyField value={url} />
                </div>
                <Link href="/docs/api#mailgun">Docs</Link>
            </div>
            <p className="m-0 border-t border-line px-3.5 py-2.5 text-ui text-ink-muted">
                {regions.length === 0
                    ? 'No region has finished setting up yet.'
                    : 'SMTP credentials and SDK access come from IAM in your AWS account.'}
            </p>
        </Card>
    );
}

function CreateKey({ base, workspace, onClose }: { base: string; workspace: string; onClose: () => void }) {
    const form = useForm({ name: '', scopes: ['*'] });
    const [preset, setPreset] = useState<'all' | 'send' | 'custom'>('all');
    const choose = (next: typeof preset) => {
        setPreset(next);
        form.setData('scopes', next === 'all' ? ['*'] : ['send']);
    };
    const toggle = (scope: string, on: boolean) =>
        form.setData('scopes', on ? [...form.data.scopes, scope] : form.data.scopes.filter((s) => s !== scope));

    return (
        <FormDrawer
            title="New API key"
            onClose={onClose}
            onSubmit={() => form.post(`${base}/api-keys`, { onSuccess: onClose })}
            submitLabel="Create key"
            submitting={form.processing}
            disabled={form.data.scopes.length === 0}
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
            <SettingRows>
                <SettingRow
                    label="Access"
                    value={accessOf(form.data.scopes)}
                    info={<span>What the key can do in {workspace}. This can’t be changed later.</span>}
                >
                    <Tabs
                        fullWidth
                        options={{ all: 'Everything', send: 'Only sending', custom: 'Choose' }}
                        value={preset}
                        onChange={choose}
                    />
                    {preset === 'custom' && (
                        <div className="flex flex-col gap-1.5">
                            {scopes.map((scope) => (
                                <CheckboxField
                                    key={scope}
                                    label={label(scope)}
                                    checked={form.data.scopes.includes(scope)}
                                    onChange={(event) => toggle(scope, event.target.checked)}
                                />
                            ))}
                        </div>
                    )}
                </SettingRow>
            </SettingRows>
        </FormDrawer>
    );
}

function RevealKey({ apiKey, plaintext, onClose }: { apiKey: ApiKey; plaintext: string; onClose: () => void }) {
    const { user } = usePage().props;

    return (
        <Drawer title="New API key" onClose={onClose} footer={<Button onClick={onClose}>Done</Button>}>
            <div>
                <h2 className="m-0 font-display text-xl font-bold">✓ {apiKey.name} is ready</h2>
                <p className="mt-1 mb-0 text-ink-muted">Copy the key into your app’s secrets now.</p>
            </div>
            <CopyField value={plaintext} />
            <Notice tone="warn">
                <b>This is the only time you’ll see this key.</b> Once you close this, Sesame can’t show it again. If
                you lose it, create a new one.
            </Notice>
            <KeyValueList
                labelWidth="110px"
                items={[
                    { label: 'Name', value: <span className="font-semibold">{apiKey.name}</span> },
                    { label: 'Access', value: accessOf(apiKey.scopes) },
                    {
                        label: 'Created',
                        value: `${dateTime(apiKey.created_at)}${user ? ` by ${user.name}` : ''}`,
                    },
                ]}
            />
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
                    <Button variant="danger" onClick={revoke} disabled={processing}>
                        Revoke key
                    </Button>
                </>
            }
        >
            <div className="flex items-center gap-2.5 rounded-control border border-line bg-subtle px-3 py-2.5 text-ui">
                <b>{apiKey.name}</b>
                <code className="font-mono text-xs text-ink-muted">{keyHint(apiKey)}</code>
                <span className="ml-auto text-xs text-ink-muted">
                    {apiKey.last_used_at ? `Last used ${ago(apiKey.last_used_at)}` : 'Never used'}
                </span>
            </div>
            <ul className="m-0 flex list-none flex-col gap-2 p-0 text-ui">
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
