import { router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import { EndpointDrawer, EndpointStatus, listensTo } from '@/components/developers/Webhooks';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import Dialog from '@/components/ui/Dialog';
import Drawer from '@/components/ui/Drawer';
import KeyValueList from '@/components/ui/KeyValueList';
import LoadMore from '@/components/ui/LoadMore';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { WebhookDelivery, WebhookEndpoint } from '@/types';

interface Props {
    endpoint: WebhookEndpoint;
    types: string[];
    deliveries: { data: WebhookDelivery[] };
}

const statuses = { pending: 'Trying', delivered: 'Delivered', failed: 'Failed' };

export default function Webhook({ endpoint, types, deliveries }: Props) {
    const { base } = useWorkspace();
    const page = usePage();
    const path = `${base}/webhooks/${endpoint.id}`;
    const [editing, setEditing] = useState(false);
    const [removing, setRemoving] = useState(false);
    const [opened, setOpened] = useState<string | null>(null);
    const [seen, setSeen] = useState<string | null>(null);
    const secret = page.flash.webhook_secret;
    const delivery = deliveries.data.find((item) => item.id === opened);
    const post = (to: string, data = {}) => router.post(`${path}/${to}`, data, { preserveScroll: true });
    const turn = (enabled: boolean) => router.put(path, { url: endpoint.url, enabled }, { preserveScroll: true });

    usePollWhile(
        deliveries.data.some((item) => item.status === 'pending' && item.attempts === 0),
        2000,
        ['deliveries', 'endpoint'],
    );

    return (
        <AppLayout title="Webhook endpoint" parent={{ label: 'Developers', href: `${base}/developers` }}>
            <PageHeader
                title={<span className="break-all">{endpoint.url}</span>}
                badge={<EndpointStatus endpoint={endpoint} />}
                description={listensTo(endpoint.event_types, types)}
                actions={
                    <>
                        <Menu
                            label="More"
                            items={[
                                { label: 'New signing secret', onSelect: () => post('secrets') },
                                ...(endpoint.enabled ? [{ label: 'Turn off', onSelect: () => turn(false) }] : []),
                                { label: 'Remove', danger: true, onSelect: () => setRemoving(true) },
                            ]}
                        />
                        <Button variant="secondary" onClick={() => setEditing(true)}>
                            Edit
                        </Button>
                        {endpoint.enabled ? (
                            <Button onClick={() => post('deliveries')}>Send test event</Button>
                        ) : (
                            <Button onClick={() => turn(true)}>Turn on</Button>
                        )}
                    </>
                }
            />

            <div className="flex flex-col gap-3">
                {endpoint.disabled_reason && (
                    <Notice tone="bad" icon="info">
                        <b>Sesame turned this off.</b> {endpoint.disabled_reason} Fix your endpoint, then turn it on.
                    </Notice>
                )}
                <Card title="Deliveries" flush>
                    <LoadMore data="deliveries">
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Event</th>
                                    <th>Status</th>
                                    <th>Answer</th>
                                    <th className="text-right">When</th>
                                </tr>
                            </thead>
                            <tbody>
                                {deliveries.data.map((item) => (
                                    <tr key={item.id}>
                                        <td>
                                            <button
                                                type="button"
                                                onClick={() => setOpened(item.id)}
                                                className="cursor-pointer border-0 bg-transparent p-0 font-semibold hover:underline"
                                            >
                                                {label(item.event_type)}
                                            </button>
                                        </td>
                                        <td>
                                            <Pill status={item.status}>{statuses[item.status]}</Pill>
                                        </td>
                                        <td className="text-ink-muted">{item.status_code ?? '–'}</td>
                                        <td className="text-right whitespace-nowrap text-ink-muted">
                                            {dateTime(item.created_at)}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </LoadMore>
                    {deliveries.data.length === 0 && (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing sent yet. Try a test event.</p>
                    )}
                </Card>
            </div>

            {editing && <EndpointDrawer endpoint={endpoint} types={types} onClose={() => setEditing(false)} />}
            {delivery && (
                <DeliveryDrawer
                    delivery={delivery}
                    onClose={() => setOpened(null)}
                    onRepeat={endpoint.enabled ? () => post('deliveries', { delivery_id: delivery.id }) : undefined}
                />
            )}
            {secret && secret !== seen && (
                <SecretDrawer
                    secret={secret}
                    rotated={endpoint.previous_secret_expires_at !== null}
                    onClose={() => setSeen(secret)}
                />
            )}
            {removing && (
                <Dialog
                    title="Remove this endpoint?"
                    lead="Your app stops hearing from Sesame here, and the list of deliveries goes too."
                    onClose={() => setRemoving(false)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setRemoving(false)}>
                                Cancel
                            </Button>
                            <Button variant="danger" onClick={() => router.delete(path)}>
                                Remove endpoint
                            </Button>
                        </>
                    }
                />
            )}
        </AppLayout>
    );
}

function SecretDrawer({ secret, rotated, onClose }: { secret: string; rotated: boolean; onClose: () => void }) {
    return (
        <Drawer title="Signing secret" onClose={onClose} footer={<Button onClick={onClose}>Done</Button>}>
            <p className="m-0 text-ink-muted">
                Your app uses this to check that a request comes from Sesame.{' '}
                <a href="/docs/api#webhooks" target="_blank" rel="noopener noreferrer">
                    How to check it
                </a>
            </p>
            <CopyField value={secret} />
            <Notice tone="warn">
                <b>You’ll only see this once.</b>{' '}
                {rotated ? 'The old secret keeps working for 24 hours.' : 'If you lose it, make a new one from “⋯”.'}
            </Notice>
        </Drawer>
    );
}

function DeliveryDrawer({
    delivery,
    onClose,
    onRepeat,
}: {
    delivery: WebhookDelivery;
    onClose: () => void;
    onRepeat?: () => void;
}) {
    return (
        <Drawer
            title={label(delivery.event_type)}
            badge={<Pill status={delivery.status}>{statuses[delivery.status]}</Pill>}
            onClose={onClose}
            footer={onRepeat && <Button onClick={onRepeat}>Send again</Button>}
        >
            <KeyValueList
                labelWidth="110px"
                items={[
                    { label: 'When', value: dateTime(delivery.created_at) },
                    { label: 'Attempts', value: delivery.attempts },
                    ...(delivery.status === 'pending' && delivery.next_attempt_at
                        ? [{ label: 'Next attempt', value: dateTime(delivery.next_attempt_at) }]
                        : []),
                    ...(delivery.error ? [{ label: 'Problem', value: delivery.error }] : []),
                    ...(delivery.response ? [{ label: 'Your app said', value: delivery.response }] : []),
                ]}
            />
            <pre className="m-0 overflow-auto rounded-control border border-line bg-fill p-3 font-mono text-xs">
                {JSON.stringify(delivery.payload, null, 2)}
            </pre>
        </Drawer>
    );
}
