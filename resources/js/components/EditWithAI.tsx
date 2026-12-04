import { Link } from '@inertiajs/react';
import { useState } from 'react';

import CopyField from '@/components/CopyField';
import Drawer from '@/components/Drawer';
import { ago } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

export interface AiPanel {
    mcp_url: string;
    reachable: boolean;
    connected: string | null;
    activity: { id: string; tool: string; summary: string; created_at: string }[];
}

const apps = ['Claude app', 'Codex app', 'Developers'] as const;

const ideas = [
    'Make the welcome email warmer and add a fallback for first_name.',
    'Check every template for missing unsubscribe links and fix them.',
    'Draft a spring sale email in our existing style, with a plain-text version.',
];

export default function EditWithAI({ ai }: { ai: AiPanel }) {
    const { name } = useWorkspace();
    const [app, setApp] = useState<(typeof apps)[number]>(ai.connected?.includes('Codex') ? 'Codex app' : 'Claude app');
    const tab = (active: boolean) =>
        `cursor-pointer rounded-md border-0 px-2.5 py-1 text-[12.5px] font-semibold ${active ? 'bg-surface text-ink shadow-card' : 'bg-transparent text-ink-muted'}`;

    return (
        <div className="flex flex-col gap-3.5 text-[13.5px]">
            {ai.connected ? (
                <>
                    <p className="m-0">
                        <b>{ai.connected}</b> is connected to {name}. Ask it in plain words; every save shows up here as
                        a new version for you to approve.
                    </p>
                    <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
                        {ideas.map((idea) => (
                            <li key={idea}>
                                <CopyField value={idea} />
                            </li>
                        ))}
                    </ul>
                </>
            ) : (
                <p className="m-0">
                    Connect Claude or Codex and ask for changes in plain words. AI apps can create and edit templates
                    and upload images. They can't approve, send or see your contacts.
                </p>
            )}

            {!ai.reachable && (
                <p className="m-0 rounded-lg bg-warn-bg px-3 py-2 text-[12.5px]">
                    The Claude and Codex apps connect from the internet, so they can't reach this address. Run Sesame on
                    a public https address, or use the Developers tab with a local CLI.
                </p>
            )}

            <div className="flex self-start rounded-lg bg-fill p-0.5">
                {apps.map((name) => (
                    <button key={name} type="button" className={tab(app === name)} onClick={() => setApp(name)}>
                        {name}
                    </button>
                ))}
            </div>
            {app === 'Claude app' && (
                <ol className="m-0 flex flex-col gap-2 pl-5">
                    <li>
                        Copy Sesame’s address: <CopyField value={ai.mcp_url} />
                    </li>
                    <li>
                        In Claude, open <b>Customize → Connectors</b> and choose <b>Add custom connector</b>.
                    </li>
                    <li>Name it Sesame, paste the address, and add it.</li>
                    <li>
                        Choose <b>Connect</b>, sign in to Sesame, pick {name} and choose <b>Allow</b>.
                    </li>
                </ol>
            )}
            {app === 'Codex app' && (
                <ol className="m-0 flex flex-col gap-2 pl-5">
                    <li>
                        Copy Sesame’s address: <CopyField value={ai.mcp_url} />
                    </li>
                    <li>
                        In Codex, open <b>Settings → Integrations → MCP servers</b> and choose <b>Add server</b>.
                    </li>
                    <li>
                        Name it sesame, choose <b>Streamable HTTP</b>, paste the address, and save.
                    </li>
                    <li>
                        Choose <b>Authenticate</b>, sign in to Sesame, pick {name} and choose <b>Allow</b>.
                    </li>
                </ol>
            )}
            {app === 'Developers' && <Developers url={ai.mcp_url} />}

            {ai.activity.length > 0 && (
                <div className="flex flex-col gap-1.5">
                    <p className="m-0 text-[12.5px] font-semibold text-ink-muted">What AI apps did lately</p>
                    <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[12.5px]">
                        {ai.activity.map((call) => (
                            <li key={call.id} className="flex gap-2">
                                <code className="font-mono">{call.tool}</code>
                                <span className="min-w-0 truncate text-ink-muted">{call.summary}</span>
                                <span className="ml-auto shrink-0 text-ink-muted">{ago(call.created_at)}</span>
                            </li>
                        ))}
                    </ul>
                </div>
            )}
        </div>
    );
}

function Developers({ url }: { url: string }) {
    const { base } = useWorkspace();

    return (
        <div className="flex flex-col gap-2">
            <p className="m-0">Claude Code and the Codex CLI sign in through your browser:</p>
            <CopyField value={`claude mcp add --transport http sesame ${url}`} />
            <CopyField value={`codex mcp add sesame --url ${url} && codex mcp login sesame`} />
            <p className="m-0">
                For scripts and CI without a browser, <Link href={`${base}/access-tokens`}>create an access token</Link>{' '}
                and send it as a bearer token.
            </p>
        </div>
    );
}

export function EditWithAIDrawer({ ai, onClose }: { ai: AiPanel; onClose: () => void }) {
    return (
        <Drawer title="Edit with AI" onClose={onClose}>
            <EditWithAI ai={ai} />
        </Drawer>
    );
}
