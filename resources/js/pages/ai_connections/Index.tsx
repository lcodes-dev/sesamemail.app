import { router } from '@inertiajs/react';
import { useState } from 'react';

import Card from '@/components/Card';
import { type AiPanel, EditWithAIDrawer } from '@/components/EditWithAI';
import Button from '@/components/Button';
import PageHeader from '@/components/PageHeader';
import AppLayout from '@/layouts/AppLayout';
import { dateTime } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

interface Connection {
    id: string;
    name: string;
    host: string;
    workspace: string | null;
    last_used_at: string;
}

export default function Index({ connections, ai }: { connections: Connection[]; ai: AiPanel }) {
    const { base } = useWorkspace();
    const [connecting, setConnecting] = useState(false);

    return (
        <AppLayout title="AI apps" parent={{ label: 'Developers', href: `${base}/developers` }}>
            <PageHeader
                title="AI apps"
                description="Apps like Claude and Codex that you signed in to Sesame. They can edit templates, never approve or send."
                actions={<Button onClick={() => setConnecting(true)}>Connect Claude or Codex</Button>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>App</th>
                            <th className="max-sm:hidden">Workspace</th>
                            <th>Last used</th>
                            <th />
                        </tr>
                    </thead>
                    <tbody>
                        {connections.map((connection) => (
                            <tr key={connection.id}>
                                <td>
                                    <span className="font-semibold">{connection.name}</span>
                                    <span className="block text-[12.5px] text-ink-muted">{connection.host}</span>
                                </td>
                                <td className="text-ink-muted max-sm:hidden">{connection.workspace}</td>
                                <td className="text-ink-muted">{dateTime(connection.last_used_at)}</td>
                                <td className="text-right">
                                    <button
                                        type="button"
                                        className="cursor-pointer border-0 bg-transparent text-[12.5px] font-semibold text-ink-muted hover:text-bad"
                                        onClick={() =>
                                            router.delete(`${base}/ai-connections/${connection.id}`, {
                                                preserveScroll: true,
                                            })
                                        }
                                    >
                                        Disconnect
                                    </button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {connections.length === 0 && (
                    <p className="m-0 px-3.5 py-4 text-ink-muted">
                        No apps yet. Connect Claude or Codex to edit templates by asking in plain words.
                    </p>
                )}
            </Card>

            {connecting && <EditWithAIDrawer ai={ai} onClose={() => setConnecting(false)} />}
        </AppLayout>
    );
}
