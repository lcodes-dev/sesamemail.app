import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import Menu from '@/components/Menu';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { clock, dateTime } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';

interface Endpoint {
    id: string;
    url: string;
    event_types: string[];
    enabled: boolean;
    waiting: number;
    waiting_since: string | null;
    last_code: number | null;
}

interface Delivery {
    id: string;
    endpoint_id: string;
    event_type: string;
    status: 'pending' | 'delivered' | 'failed';
    attempts: number;
    response_code: number | null;
    created_at: string;
}

interface Props {
    endpoints: Endpoint[];
    deliveries: Delivery[];
    success_rates: { endpoint_id: string; delivered: number; total: number }[];
    secret: string | null;
    rotated_at: string | null;
    event_types: string[];
    can_manage: boolean;
}

export default function Index({
    endpoints,
    deliveries,
    success_rates,
    secret,
    rotated_at,
    event_types,
    can_manage,
}: Props) {
    const { base } = useWorkspace();
    const requested = useQuery().has('add');
    const [adding, setAdding] = useState(can_manage && requested);
    const post = (path: string) => router.post(`${base}${path}`, {}, { preserveScroll: true });
    const urlOf = (id: string) => endpoints.find((endpoint) => endpoint.id === id)?.url ?? '';

    return (
        <AppLayout title="Webhooks" parent={{ label: 'Developers', href: `${base}/developers` }}>
            <PageHeader
                title="Webhooks"
                description="Sesame posts every event to your endpoints, signed so you can check it came from here."
                actions={can_manage && <Button onClick={() => setAdding(true)}>Add endpoint</Button>}
            />

            <div className="flex flex-col gap-3">
                {endpoints
                    .filter((endpoint) => endpoint.enabled && endpoint.waiting > 0)
                    .map((endpoint) => (
                        <Failing
                            key={endpoint.id}
                            endpoint={endpoint}
                            onRetry={can_manage ? () => post(`/webhooks/${endpoint.id}/retries`) : undefined}
                            onTest={can_manage ? () => post(`/webhooks/${endpoint.id}/tests`) : undefined}
                        />
                    ))}

                <Card title="Endpoints" flush>
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>URL</th>
                                <th>Status</th>
                                <th className="max-md:hidden">Events</th>
                                <th className="max-sm:hidden">Delivered, 7 days</th>
                                {can_manage && <th />}
                            </tr>
                        </thead>
                        <tbody>
                            {endpoints.map((endpoint) => {
                                const rate = success_rates.find((rate) => rate.endpoint_id === endpoint.id);
                                const failing = endpoint.enabled && endpoint.waiting > 0;

                                return (
                                    <tr key={endpoint.id}>
                                        <td className="font-mono text-[12.5px] break-all">{endpoint.url}</td>
                                        <td>
                                            {!endpoint.enabled ? (
                                                <Pill tone="neutral">Off</Pill>
                                            ) : failing ? (
                                                <Pill tone="bad">Failing</Pill>
                                            ) : (
                                                <Pill tone="ok">Healthy</Pill>
                                            )}
                                        </td>
                                        <td className="text-ink-muted max-md:hidden">
                                            {endpoint.event_types.join(', ')}
                                        </td>
                                        <td className="tabular-nums max-sm:hidden">
                                            {rate ? `${rate.delivered} of ${rate.total}` : '—'}
                                        </td>
                                        {can_manage && (
                                            <td className="text-right whitespace-nowrap">
                                                <span className="inline-flex gap-1.5">
                                                    <Button
                                                        variant="secondary"
                                                        onClick={() => post(`/webhooks/${endpoint.id}/tests`)}
                                                    >
                                                        Send test
                                                    </Button>
                                                    <Menu
                                                        label="More actions"
                                                        items={[
                                                            {
                                                                label: endpoint.enabled ? 'Turn off' : 'Turn on',
                                                                onSelect: () =>
                                                                    router.put(
                                                                        `${base}/webhooks/${endpoint.id}`,
                                                                        {
                                                                            url: endpoint.url,
                                                                            event_types: endpoint.event_types,
                                                                            enabled: !endpoint.enabled,
                                                                        },
                                                                        { preserveScroll: true },
                                                                    ),
                                                            },
                                                            {
                                                                label: 'Delete',
                                                                danger: true,
                                                                onSelect: () =>
                                                                    router.delete(`${base}/webhooks/${endpoint.id}`),
                                                            },
                                                        ]}
                                                    />
                                                </span>
                                            </td>
                                        )}
                                    </tr>
                                );
                            })}
                        </tbody>
                    </table>
                    {endpoints.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No endpoints yet.</p>}
                </Card>

                <Card title="Recent deliveries" flush>
                    <table className="data-table">
                        <tbody>
                            {deliveries.map((delivery) => (
                                <tr key={delivery.id}>
                                    <td className="whitespace-nowrap text-ink-muted max-sm:hidden">
                                        {dateTime(delivery.created_at)}
                                    </td>
                                    <td>
                                        <span className="capitalize">{delivery.event_type.replace('_', ' ')}</span>
                                        <span className="block text-xs text-ink-muted sm:hidden">
                                            {dateTime(delivery.created_at)}
                                        </span>
                                    </td>
                                    <td className="font-mono text-xs break-all text-ink-muted max-md:hidden">
                                        {urlOf(delivery.endpoint_id)}
                                    </td>
                                    <td className="text-right">
                                        <Pill status={delivery.status}>
                                            <span className="capitalize">{delivery.status}</span>
                                            {delivery.attempts > 1 && ` · ${delivery.attempts} tries`}
                                        </Pill>
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {deliveries.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing sent yet.</p>}
                </Card>

                <Card
                    title="Signing secret"
                    description={rotated_at && `Last rotated ${dateTime(rotated_at)}`}
                    actions={
                        can_manage && (
                            <Button variant="secondary" onClick={() => post('/webhook-secret-rotations')}>
                                {secret ? 'Rotate' : 'Create'} secret
                            </Button>
                        )
                    }
                >
                    <div className="flex flex-col gap-2.5 text-[13.5px]">
                        {secret && <CopyField value={secret} masked />}
                        <p className="m-0 text-ink-muted">
                            Each request carries{' '}
                            <code className="font-mono">Sesame-Signature: t=&lt;unix time&gt;,v1=&lt;hex&gt;</code>, an
                            HMAC-SHA256 of <code className="font-mono">&lt;t&gt;.&lt;body&gt;</code> with your secret.
                            After a rotation the old secret also signs for 24 hours.
                        </p>
                    </div>
                </Card>
            </div>

            {adding && <AddEndpoint base={base} eventTypes={event_types} onClose={() => setAdding(false)} />}
        </AppLayout>
    );
}

function Failing({ endpoint, onRetry, onTest }: { endpoint: Endpoint; onRetry?: () => void; onTest?: () => void }) {
    return (
        <Card
            title={
                endpoint.last_code
                    ? `${endpoint.url} is returning HTTP ${endpoint.last_code}`
                    : `${endpoint.url} can’t be reached`
            }
            description="Sesame keeps the events and tries again."
        >
            <div className="flex flex-wrap items-center gap-3">
                <p className="m-0 flex-1 text-[13px] text-ink-muted">
                    <b className="mr-1.5 text-2xl text-bad">{endpoint.waiting}</b>
                    waiting{endpoint.waiting_since && ` since ${clock(endpoint.waiting_since)}`}
                </p>
                {onRetry && <Button onClick={onRetry}>Retry now</Button>}
                {onTest && (
                    <Button variant="secondary" onClick={onTest}>
                        Send test
                    </Button>
                )}
            </div>
        </Card>
    );
}

function AddEndpoint({ base, eventTypes, onClose }: { base: string; eventTypes: string[]; onClose: () => void }) {
    const form = useForm({ url: '', event_types: ['delivery', 'bounce', 'complaint'] });
    const toggle = (type: string) =>
        form.setData(
            'event_types',
            form.data.event_types.includes(type)
                ? form.data.event_types.filter((other) => other !== type)
                : [...form.data.event_types, type],
        );
    const submit = () => form.post(`${base}/webhooks`, { onSuccess: onClose });

    return (
        <Drawer
            title="Add an endpoint"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Add endpoint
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
                    label="URL"
                    placeholder="https://api.acme.io/hooks/sesame"
                    mono
                    autoFocus
                    value={form.data.url}
                    onChange={(event) => form.setData('url', event.target.value)}
                    error={form.errors.url}
                />
                <div>
                    <span className="mb-1.5 block text-[12.5px] font-semibold text-ink-muted">Events</span>
                    <div className="flex flex-wrap gap-1.5">
                        {eventTypes.map((type) => (
                            <button
                                key={type}
                                type="button"
                                aria-pressed={form.data.event_types.includes(type)}
                                onClick={() => toggle(type)}
                                className="min-h-8 cursor-pointer rounded-full border border-line bg-surface px-3 text-[12.5px] font-semibold text-ink aria-pressed:border-ink aria-pressed:bg-ink aria-pressed:text-page"
                            >
                                {type}
                            </button>
                        ))}
                    </div>
                    {form.errors.event_types && <span className="text-xs text-bad">{form.errors.event_types}</span>}
                </div>
            </form>
        </Drawer>
    );
}
