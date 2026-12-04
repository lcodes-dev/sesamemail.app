import { router } from '@inertiajs/react';

import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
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

export default function Index({ connections, mcp_url }: { connections: Connection[]; mcp_url: string }) {
    const { base } = useWorkspace();

    return (
        <AppLayout title="AI apps">
            <PageHeader
                title="AI apps"
                description="Apps like Claude and Codex that you signed in to Sesame. They can edit templates, never approve or send."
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
                        No apps yet. In the Claude app, add a custom connector with this address and sign in.
                    </p>
                )}
            </Card>

            <div className="mt-4 grid max-w-[560px] gap-2">
                <p className="m-0 text-[12.5px] font-semibold text-ink-muted">Sesame’s address for AI apps</p>
                <CopyField value={mcp_url} />
            </div>
        </AppLayout>
    );
}
