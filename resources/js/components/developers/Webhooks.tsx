import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField } from '@/components/ui/Field';
import Info from '@/components/ui/Info';
import Pill from '@/components/ui/Pill';
import { Counted } from '@/components/ui/primitives';
import SettingRow, { SettingRows } from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { WebhookEndpoint } from '@/types';

// The same events a new endpoint gets when none are chosen: `events.Problems` on the server.
const problems = ['email.bounced', 'email.complained', 'email.rejected', 'email.failed', 'contact.unsubscribed'];

type Preset = 'problems' | 'all' | 'custom';

function presetOf(chosen: string[], all: string[]): Preset {
    if (chosen.length === all.length) {
        return 'all';
    }

    return chosen.length === problems.length && problems.every((type) => chosen.includes(type)) ? 'problems' : 'custom';
}

export function listensTo(chosen: string[], all: string[]) {
    const preset = presetOf(chosen, all);
    if (preset !== 'custom') {
        return preset === 'all' ? 'Everything' : 'Problems and unsubscribes';
    }

    return chosen.length === 1 ? label(chosen[0]) : `${chosen.length} kinds of events`;
}

export function EndpointStatus({ endpoint }: { endpoint: WebhookEndpoint }) {
    if (!endpoint.enabled) {
        return <Pill tone={endpoint.disabled_reason ? 'bad' : 'neutral'}>Off</Pill>;
    }

    return endpoint.failing_since ? <Pill tone="warn">Failing</Pill> : <Pill tone="ok">On</Pill>;
}

export default function WebhooksCard({
    endpoints,
    types,
    onAdd,
}: {
    endpoints: WebhookEndpoint[];
    types: string[];
    onAdd: () => void;
}) {
    const { base } = useWorkspace();

    return (
        <Card
            title={
                <>
                    <Counted count={endpoints.length} tone="neutral">
                        Webhooks
                    </Counted>
                    <Info label="webhooks">
                        <span>
                            Sesame sends a signed request to your app as soon as something happens, like a bounce or an
                            unsubscribe.
                        </span>
                        <Link href="/docs/api#webhooks">How to check the signature</Link>
                    </Info>
                </>
            }
            description="Tell your app about bounces, unsubscribes and more."
            actions={
                <Button variant="secondary" onClick={onAdd}>
                    Add endpoint
                </Button>
            }
            flush
        >
            <table className="data-table">
                <tbody>
                    {endpoints.map((endpoint) => (
                        <tr
                            key={endpoint.id}
                            className="cursor-pointer"
                            onClick={() => router.visit(`${base}/webhooks/${endpoint.id}`)}
                        >
                            <td className="max-w-0">
                                <Link
                                    href={`${base}/webhooks/${endpoint.id}`}
                                    className="block truncate font-semibold"
                                    onClick={(event) => event.stopPropagation()}
                                >
                                    {endpoint.url}
                                </Link>
                            </td>
                            <td className="w-0 whitespace-nowrap text-ink-muted">
                                {listensTo(endpoint.event_types, types)}
                            </td>
                            <td className="w-0 text-right">
                                <EndpointStatus endpoint={endpoint} />
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
            {endpoints.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No endpoints yet.</p>}
        </Card>
    );
}

export function EndpointDrawer({
    endpoint,
    types,
    onClose,
}: {
    endpoint?: WebhookEndpoint;
    types: string[];
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useForm({ url: endpoint?.url ?? '', event_types: endpoint?.event_types ?? problems });
    const [preset, setPreset] = useState<Preset>(() => presetOf(form.data.event_types, types));
    const choose = (next: Preset) => {
        setPreset(next);
        if (next !== 'custom') {
            form.setData('event_types', next === 'all' ? types : problems);
        }
    };
    const submit = () => {
        const options = { preserveScroll: true, onSuccess: onClose };
        if (endpoint) {
            form.put(`${base}/webhooks/${endpoint.id}`, options);
        } else {
            form.post(`${base}/webhooks`, options);
        }
    };
    const toggle = (type: string, on: boolean) =>
        form.setData(
            'event_types',
            on ? [...form.data.event_types, type] : form.data.event_types.filter((t) => t !== type),
        );

    return (
        <FormDrawer
            title={endpoint ? 'Edit endpoint' : 'Add endpoint'}
            onClose={onClose}
            onSubmit={submit}
            submitLabel={endpoint ? 'Save' : 'Add endpoint'}
            submitting={form.processing}
            disabled={form.data.event_types.length === 0}
        >
            <Field
                label="Address in your app"
                type="url"
                placeholder="https://example.com/webhooks/sesame"
                autoFocus
                mono
                value={form.data.url}
                onChange={(event) => form.setData('url', event.target.value)}
                error={form.errors.url}
            />
            <SettingRows>
                <SettingRow label="Events" value={listensTo(form.data.event_types, types)}>
                    <Tabs
                        fullWidth
                        options={{ problems: 'Problems', all: 'Everything', custom: 'Choose' }}
                        value={preset}
                        onChange={choose}
                    />
                    {preset === 'custom' && (
                        <div className="flex flex-col gap-1.5">
                            {types.map((type) => (
                                <CheckboxField
                                    key={type}
                                    label={label(type)}
                                    checked={form.data.event_types.includes(type)}
                                    onChange={(event) => toggle(type, event.target.checked)}
                                />
                            ))}
                        </div>
                    )}
                </SettingRow>
            </SettingRows>
        </FormDrawer>
    );
}
