import { Link } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import CopyField from '@/components/CopyField';
import Drawer from '@/components/Drawer';
import Tabs from '@/components/Tabs';
import { useToast } from '@/components/Toast';
import { clock } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

export interface AiPanel {
    mcp_url: string;
    reachable: boolean;
    connected: string | null;
    activity: { id: string; tool: string; summary: string; created_at: string }[];
}

const ideas = [
    'Put the unsubscribe link back',
    'Make the headline shorter',
    'Translate it to Italian',
    'Use our brand colour for the button',
];

export default function EditWithAI({ ai }: { ai: AiPanel }) {
    const { base, name } = useWorkspace();
    const toast = useToast();
    const [connecting, setConnecting] = useState(false);

    if (!ai.connected) {
        return (
            <div className="flex flex-col gap-3 text-[13.5px]">
                <div>
                    <p className="m-0 font-semibold">Edit this template in plain words</p>
                    <p className="mt-1 mb-0 text-ink-muted">
                        Ask Claude or Codex for a change and it saves a new version here. Nothing goes out until you
                        approve it.
                    </p>
                </div>
                <Button onClick={() => setConnecting(true)}>Connect Claude or Codex</Button>
                <p className="m-0 text-[12.5px] text-ink-muted">
                    Takes a minute, once for the whole workspace. Manage it later in{' '}
                    <Link href={`${base}/developers`} className="font-semibold text-ink">
                        Developers → AI apps
                    </Link>
                    .
                </p>
                {connecting && <ConnectDrawer ai={ai} onClose={() => setConnecting(false)} />}
            </div>
        );
    }

    const copy = async (idea: string) => {
        await navigator.clipboard.writeText(idea);
        toast(`Copied. Paste it into ${ai.connected}.`);
    };

    return (
        <div className="flex flex-col gap-2.5 text-[13.5px]">
            <p className="m-0 flex items-center gap-2 rounded-lg bg-ok-bg px-3 py-2 font-semibold text-ok">
                <span className="size-2 rounded-full bg-ok" />
                {ai.connected} is connected to {name}
            </p>
            <p className="m-0 text-[12.5px] text-ink-muted">
                Ask {ai.connected} in plain words. Press an idea to copy it.
            </p>
            {ideas.map((idea) => (
                <button
                    key={idea}
                    type="button"
                    onClick={() => void copy(idea)}
                    className="flex cursor-pointer items-center rounded-lg border border-line bg-surface px-3 py-2 text-left text-[13px] hover:border-ink-muted"
                >
                    “{idea}”<span className="ml-auto pl-2 text-[11.5px] text-ink-muted">copy</span>
                </button>
            ))}
            {ai.activity.length > 0 && (
                <>
                    <p className="mt-1 mb-0 text-[12.5px] text-ink-muted">What {ai.connected} did</p>
                    <ul className="m-0 flex max-h-48 list-none flex-col overflow-auto rounded-[10px] bg-panel px-3 py-2.5 font-mono text-xs leading-[1.8] text-panel-ink">
                        {[...ai.activity].reverse().map((call) => (
                            <li key={call.id} className="truncate">
                                <span className="text-panel-muted">{clock(call.created_at)}</span>{' '}
                                <span className="text-panel-ok">{call.tool}</span> {call.summary}
                            </li>
                        ))}
                    </ul>
                </>
            )}
        </div>
    );
}

const apps = ['Claude app', 'Codex app', 'Developers'] as const;

export function ConnectDrawer({ ai, onClose }: { ai: AiPanel; onClose: () => void }) {
    const { name } = useWorkspace();
    const [app, setApp] = useState<(typeof apps)[number]>('Claude app');
    const short = app === 'Codex app' ? 'Codex' : 'Claude';

    return (
        <Drawer
            title="Connect Claude or Codex"
            description={`Let an AI app draft templates for ${name}. You stay in charge of what goes out.`}
            onClose={onClose}
            footer={
                <>
                    <span className="text-[12.5px] text-ink-muted">Shows up under AI apps once you press Allow.</span>
                    <Button onClick={onClose}>Done</Button>
                </>
            }
        >
            <Tabs options={apps} value={app} onChange={setApp} />
            {!ai.reachable && app !== 'Developers' && (
                <p className="m-0 rounded-[10px] bg-warn-bg px-3 py-2.5 text-[13px]">
                    The {short} app connects from the internet, so it can’t reach this address. Run Sesame on a public
                    https address, or use the Developers tab with a local CLI.
                </p>
            )}
            {app === 'Developers' ? (
                <Developers url={ai.mcp_url} />
            ) : (
                <>
                    <ol className="m-0 flex list-none flex-col gap-3.5 p-0 text-[13.5px]">
                        <Step number={1} title="Copy the Sesame MCP address">
                            <CopyField value={ai.mcp_url} />
                            {short} reaches {name}’s templates through it.
                        </Step>
                        {app === 'Claude app' ? (
                            <Step number={2} title="Add it as a custom connector in Claude">
                                In Claude, open <b>Customize → Connectors → Add custom connector</b>, name it Sesame and
                                paste the address.
                            </Step>
                        ) : (
                            <Step number={2} title="Add it as an MCP server in Codex">
                                In Codex, open <b>Settings → MCP servers → Add server</b>, name it sesame, choose{' '}
                                <b>Streamable HTTP</b>, paste the address and save. Then choose <b>Authenticate</b>.
                            </Step>
                        )}
                        <Step number={3} title="Sign in to Sesame">
                            {short} opens a Sesame sign-in window. Use your {name} account.
                        </Step>
                        <Step number={4} title="Press Allow">
                            {short} can read and write {name}’s templates and their images, nothing else.
                        </Step>
                    </ol>
                    <p className="m-0 rounded-[10px] bg-info-bg px-3 py-2.5 text-[13px]">
                        <b>You approve every version {short} makes.</b> It saves drafts, and nothing goes out until
                        someone at {name} approves it.
                    </p>
                </>
            )}
        </Drawer>
    );
}

function Step({ number, title, children }: { number: number; title: string; children: React.ReactNode }) {
    return (
        <li className="flex gap-3">
            <span className="grid size-6 shrink-0 place-items-center rounded-full bg-fill text-xs font-bold">
                {number}
            </span>
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                <b>{title}</b>
                <span className="text-ink-muted">{children}</span>
            </div>
        </li>
    );
}

function Developers({ url }: { url: string }) {
    const { base } = useWorkspace();

    return (
        <div className="flex flex-col gap-2 text-[13.5px]">
            <p className="m-0">Claude Code and the Codex CLI sign in through your browser:</p>
            <CopyField value={`claude mcp add --transport http sesame ${url}`} />
            <CopyField value={`codex mcp add sesame --url ${url} && codex mcp login sesame`} />
            <p className="m-0">
                For CI and scripts without a browser, make a{' '}
                <Link href={`${base}/developers?token=1`} className="font-semibold">
                    new token
                </Link>{' '}
                and send it as a bearer token.
            </p>
        </div>
    );
}
