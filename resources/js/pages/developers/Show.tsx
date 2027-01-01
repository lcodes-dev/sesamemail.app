import { router } from '@inertiajs/react';
import { useState } from 'react';

import ApiKeysCard from '@/components/developers/ApiKeysCard';
import DirectSending from '@/components/developers/DirectSending';
import WebhooksCard, { EndpointDrawer } from '@/components/developers/Webhooks';
import { type AiPanel, ConnectDrawer } from '@/components/EditWithAI';
import Button, { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import { RowAction } from '@/components/ui/primitives';
import AppLayout from '@/layouts/AppLayout';
import { ago } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { ApiKeyFailure, ApiKeySummary, SendCredential, WebhookEndpoint } from '@/types';

interface Connection {
    id: string;
    name: string;
    connected_by: string;
    mine: boolean;
    last_used_at: string;
}

interface Props {
    keys: ApiKeySummary[];
    api_failures: ApiKeyFailure[];
    send_credentials: SendCredential[];
    regions: { region: string; smtp_host: string; configuration_set: string | null }[];
    connections: Connection[];
    mailgun_url: string;
    ai: AiPanel;
    webhooks: WebhookEndpoint[];
    types: string[];
    can_manage_aws: boolean;
    send_permissions_outdated: boolean;
    update_permissions_url: string | null;
}

export default function Show(props: Props) {
    const {
        keys,
        api_failures,
        send_credentials,
        regions,
        connections,
        mailgun_url,
        ai,
        webhooks,
        types,
        can_manage_aws,
        send_permissions_outdated,
        update_permissions_url,
    } = props;
    const { base, name } = useWorkspace();
    const [adding, setAdding] = useState(false);
    const [connecting, setConnecting] = useState(false);

    return (
        <AppLayout title="Developers">
            <PageHeader
                title="Developers"
                description={`Keys, sending setup and AI apps for ${name}, in one place.`}
                actions={
                    <ButtonLink href="/docs/api" variant="secondary">
                        API docs
                    </ButtonLink>
                }
            />

            <div className="grid items-start gap-3 lg:grid-cols-2">
                <div className="lg:col-span-2">
                    <ApiKeysCard keys={keys} failures={api_failures} />
                </div>

                <div className="grid min-w-0 gap-3">
                    <WebhooksCard endpoints={webhooks} types={types} onAdd={() => setAdding(true)} />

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
                                        <td className="text-right whitespace-nowrap text-ink-muted">
                                            {ago(connection.last_used_at)}
                                        </td>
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

                <DirectSending
                    regions={regions}
                    url={mailgun_url}
                    credentials={send_credentials}
                    canManageAws={can_manage_aws}
                    permissionsOutdated={send_permissions_outdated}
                    updatePermissionsUrl={update_permissions_url}
                />
            </div>

            {adding && <EndpointDrawer types={types} onClose={() => setAdding(false)} />}
            {connecting && <ConnectDrawer ai={ai} onClose={() => setConnecting(false)} />}
        </AppLayout>
    );
}
