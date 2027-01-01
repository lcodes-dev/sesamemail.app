import { router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import Dialog from '@/components/ui/Dialog';
import Drawer, { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField } from '@/components/ui/Field';
import KeyValueList from '@/components/ui/KeyValueList';
import Notice from '@/components/ui/Notice';
import Pill, { type Tone } from '@/components/ui/Pill';
import { RowAction } from '@/components/ui/primitives';
import SettingRow, { SettingRows } from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { ago, dateTime, day, keyHint, longDay, plural } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { ApiKey, ApiKeyFailure, ApiKeySummary } from '@/types';

const scopes = ['send', 'marketing', 'webhooks:manage', 'events:write', 'stats:read'];
const dayMs = 86_400_000;

const expirationOptions = {
    never: 'Never',
    '30': '30 days',
    '90': '90 days',
    year: '1 year',
    custom: 'Custom',
} as const;

type ExpirationPreset = keyof typeof expirationOptions;

export default function ApiKeysCard({ keys, failures }: { keys: ApiKeySummary[]; failures: ApiKeyFailure[] }) {
    const { base, name } = useWorkspace();
    const page = usePage();
    const query = useQuery();
    const [tab, setTab] = useState<'keys' | 'failures'>('keys');
    const [creating, setCreating] = useState(query.has('create'));
    const [revoking, setRevoking] = useState<ApiKey | null>(null);
    const [revealed, setRevealed] = useState<string | null>(null);
    const [keyFilter, setKeyFilter] = useState('');
    const created = page.flash.api_key;
    const shownFailures = keyFilter ? failures.filter((failure) => failure.api_key_id === keyFilter) : failures;
    const filterKeys = new Map<string, string>();
    for (const key of keys) {
        filterKeys.set(key.id, key.name);
    }
    for (const failure of failures) {
        if (!filterKeys.has(failure.api_key_id)) {
            filterKeys.set(failure.api_key_id, failure.key_name);
        }
    }

    return (
        <>
            <Card
                title={
                    <Tabs
                        options={{
                            keys: `Keys (${keys.length})`,
                            failures: `Failed requests (${failures.length})`,
                        }}
                        value={tab}
                        onChange={setTab}
                    />
                }
                description="Your apps send email through Sesame’s API with these. Shown once."
                actions={<Button onClick={() => setCreating(true)}>Create key</Button>}
                flush
            >
                {tab === 'keys' ? (
                    <>
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Name</th>
                                    <th>Key</th>
                                    <th>Access</th>
                                    <th>30d usage</th>
                                    <th>Last used</th>
                                    <th />
                                </tr>
                            </thead>
                            <tbody>
                                {keys.map((key) => (
                                    <tr key={key.id}>
                                        <td>
                                            <span className="flex flex-wrap items-center gap-1.5">
                                                <span className="font-semibold">{key.name}</span>
                                                <Expiry apiKey={key} />
                                            </span>
                                        </td>
                                        <td>
                                            <code className="font-mono text-ui">{keyHint(key)}</code>
                                        </td>
                                        <td className="text-ink-muted">{accessOf(key.scopes)}</td>
                                        <td className="text-ink-muted">
                                            {key.requests_30d === 0 ? (
                                                'No requests yet'
                                            ) : (
                                                <>
                                                    {plural(key.requests_30d, 'request')} ·{' '}
                                                    {plural(key.errors_30d, 'error')}
                                                </>
                                            )}
                                        </td>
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
                    </>
                ) : (
                    <>
                        <div className="border-b border-line px-3.5 py-2.5">
                            <select
                                aria-label="Filter failed requests by API key"
                                value={keyFilter}
                                onChange={(event) => setKeyFilter(event.target.value)}
                                className="h-9 rounded-lg border border-line bg-surface px-2.5 text-ui"
                            >
                                <option value="">All keys</option>
                                {[...filterKeys].map(([id, keyName]) => (
                                    <option key={id} value={id}>
                                        {keyName}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Request</th>
                                    <th>Status</th>
                                    <th>Error</th>
                                    <th>Key</th>
                                    <th className="text-right">Duration</th>
                                    <th className="text-right">When</th>
                                </tr>
                            </thead>
                            <tbody>
                                {shownFailures.map((failure) => (
                                    <tr key={failure.id}>
                                        <td className="font-mono text-xs whitespace-nowrap">
                                            {failure.method} {failure.path}
                                        </td>
                                        <td>
                                            <Pill tone={failureTone(failure.status)}>{failure.status}</Pill>
                                        </td>
                                        <td>
                                            {failure.error_code && (
                                                <code className="block font-mono text-xs text-ink-muted">
                                                    {failure.error_code}
                                                </code>
                                            )}
                                            <span className="block max-w-md wrap-break-word">
                                                {failure.error_message ?? (failure.error_code ? '' : '–')}
                                            </span>
                                        </td>
                                        <td className="text-ink-muted">{failure.key_name}</td>
                                        <td className="text-right whitespace-nowrap text-ink-muted tabular-nums">
                                            {failure.duration_ms} ms
                                        </td>
                                        <td
                                            className="text-right whitespace-nowrap text-ink-muted"
                                            title={dateTime(failure.created_at)}
                                        >
                                            {ago(failure.created_at)}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                        {shownFailures.length === 0 && (
                            <p className="m-0 px-3.5 py-4 text-ink-muted">No failed API requests.</p>
                        )}
                    </>
                )}
            </Card>

            {creating && <CreateKey base={base} workspace={name} onClose={() => setCreating(false)} />}
            {created && revealed !== created && keys[0] && (
                <RevealKey apiKey={keys[0]} plaintext={created} onClose={() => setRevealed(created)} />
            )}
            {revoking && <RevokeKey base={base} apiKey={revoking} onClose={() => setRevoking(null)} />}
        </>
    );
}

function Expiry({ apiKey }: { apiKey: ApiKey }) {
    if (!apiKey.expires_at) {
        return null;
    }
    const expiresAt = new Date(apiKey.expires_at).getTime();
    if (expiresAt <= Date.now()) {
        return <Pill tone="bad">Expired</Pill>;
    }
    const days = Math.ceil((expiresAt - Date.now()) / dayMs);
    if (days <= 14) {
        return <Pill tone="warn">Expires in {days}d</Pill>;
    }

    return <span className="text-xs text-ink-muted">Expires {day(apiKey.expires_at)}</span>;
}

function failureTone(status: number): Tone {
    if (status >= 500 || status === 401 || status === 403) {
        return 'bad';
    }
    if (status === 429) {
        return 'warn';
    }

    return 'info';
}

function accessOf(granted: string[]) {
    return granted.includes('*') ? 'Everything' : granted.map(label).join(', ');
}

function localDate(offsetDays = 0) {
    const date = new Date(Date.now() + offsetDays * dayMs);

    return [date.getFullYear(), date.getMonth() + 1, date.getDate()]
        .map((part) => String(part).padStart(2, '0'))
        .join('-');
}

function expiresAtFor(preset: ExpirationPreset, customDate: string): string | null {
    if (preset === 'never') {
        return null;
    }
    if (preset === 'custom') {
        return customDate ? new Date(`${customDate}T23:59:59`).toISOString() : null;
    }
    if (preset === 'year') {
        const at = new Date();
        at.setFullYear(at.getFullYear() + 1);
        return at.toISOString();
    }

    return new Date(Date.now() + Number(preset) * dayMs).toISOString();
}

function CreateKey({ base, workspace, onClose }: { base: string; workspace: string; onClose: () => void }) {
    const form = useForm({ name: '', scopes: ['*'], expires_at: null as string | null });
    const [preset, setPreset] = useState<'all' | 'send' | 'custom'>('all');
    const [expiration, setExpiration] = useState<ExpirationPreset>('never');
    const [customDate, setCustomDate] = useState(() => localDate(30));
    const choose = (next: typeof preset) => {
        setPreset(next);
        form.setData('scopes', next === 'all' ? ['*'] : ['send']);
    };
    const toggle = (scope: string, on: boolean) =>
        form.setData('scopes', on ? [...form.data.scopes, scope] : form.data.scopes.filter((s) => s !== scope));
    const chooseExpiration = (next: ExpirationPreset) => {
        setExpiration(next);
        form.setData('expires_at', expiresAtFor(next, customDate));
    };
    const chooseDate = (value: string) => {
        setCustomDate(value);
        form.setData('expires_at', expiresAtFor('custom', value));
    };
    const disabled = form.data.scopes.length === 0 || (expiration === 'custom' && !customDate);

    return (
        <FormDrawer
            title="New API key"
            onClose={onClose}
            onSubmit={() => form.post(`${base}/api-keys`, { onSuccess: onClose })}
            submitLabel="Create key"
            submitting={form.processing}
            disabled={disabled}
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
                <SettingRow
                    label="Expiration"
                    value={form.data.expires_at ? longDay(form.data.expires_at) : 'Never'}
                    info={<span>The key stops working after this date. You can revoke it sooner.</span>}
                >
                    <Tabs fullWidth options={expirationOptions} value={expiration} onChange={chooseExpiration} />
                    {expiration === 'custom' && (
                        <Field
                            label="Expires on"
                            type="date"
                            min={localDate()}
                            value={customDate}
                            onChange={(event) => chooseDate(event.target.value)}
                            error={form.errors.expires_at}
                        />
                    )}
                    {expiration !== 'custom' && form.errors.expires_at && (
                        <span className="text-xs text-bad">{form.errors.expires_at}</span>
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
                    { label: 'Expires', value: apiKey.expires_at ? longDay(apiKey.expires_at) : 'Never' },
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
