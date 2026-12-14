import { Fragment, useEffect, useState } from 'react';

import Icon from '@/components/ui/Icon';
import { Kbd } from '@/components/ui/primitives';
import {
    type Command,
    type CommandMenu,
    buildSuggestions,
    contactCommand,
    conversationCommand,
    loadCommandMenu,
    matchingCommands,
    templateCommand,
} from '@/lib/commands';

export type { Command };

interface Group {
    title: string;
    commands: Command[];
}

export function usePaletteShortcut(toggle: () => void) {
    useEffect(() => {
        const onKey = (event: KeyboardEvent) => {
            if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
                event.preventDefault();
                toggle();
            }
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    }, [toggle]);
}

/**
 * The ⌘K menu. Just opened, it offers what's waiting on the team and the common actions; typed into, it finds actions,
 * pages, conversations, templates and contacts. Pages are reachable by name but not listed until typed.
 */
export default function CommandPalette({
    common,
    more,
    workspace,
    onClose,
}: {
    common: Command[];
    more: Command[];
    workspace?: { base: string; name: string; me: string };
    onClose: () => void;
}) {
    const [query, setQuery] = useState('');
    const [active, setActive] = useState(0);
    const [menu, setMenu] = useState<CommandMenu | null>(null);
    const [found, setFound] = useState<CommandMenu | null>(null);
    const typed = query.trim();
    const base = workspace?.base;

    useEffect(() => {
        if (!base) {
            return;
        }
        const controller = new AbortController();
        loadCommandMenu(`${base}/command-menu`, controller.signal).then(setMenu, () => {});
        return () => controller.abort();
    }, [base]);

    useEffect(() => {
        setFound(null);
        if (!base || typed.length < 2) {
            return;
        }
        const controller = new AbortController();
        const timer = setTimeout(
            () =>
                loadCommandMenu(`${base}/command-menu?${new URLSearchParams({ q: typed })}`, controller.signal).then(
                    setFound,
                    () => {},
                ),
            150,
        );
        return () => {
            clearTimeout(timer);
            controller.abort();
        };
    }, [base, typed]);

    const waiting = menu && workspace ? buildSuggestions(menu, workspace) : [];
    const words = typed.toLowerCase().replace(/^[#@]/, '');
    const scoped = typed.startsWith('#') || typed.startsWith('@');
    const groups: Group[] =
        typed && base
            ? [
                  {
                      title: 'Actions',
                      commands: scoped ? [] : matchingCommands([...waiting, ...common, ...more], words),
                  },
                  {
                      title: 'Conversations',
                      commands: (found?.conversations ?? []).map((item) => conversationCommand(item, base)),
                  },
                  {
                      title: 'Templates',
                      commands: (found?.templates ?? []).map((item) => templateCommand(item, base)),
                  },
                  {
                      title: 'Contacts',
                      commands: (found?.contacts ?? []).map((item) => contactCommand(item, base)),
                  },
              ]
            : typed
              ? [{ title: 'Actions', commands: matchingCommands([...common, ...more], words) }]
              : [
                    { title: 'Waiting on you', commands: waiting },
                    { title: 'Common actions', commands: common },
                ];
    const shown = groups.filter((group) => group.commands.length > 0);
    const flat = shown.flatMap((group) => group.commands);
    const current = flat[Math.min(active, flat.length - 1)];

    const run = (command: Command | undefined) => {
        if (command) {
            onClose();
            (command.choices?.[0]?.run ?? command.run)();
        }
    };

    const onKeyDown = (event: React.KeyboardEvent) => {
        if (event.key === 'Escape') {
            if (query) {
                setQuery('');
                setActive(0);
            } else {
                onClose();
            }
        } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault();
            const move = event.key === 'ArrowDown' ? 1 : -1;
            setActive((active + move + flat.length) % Math.max(flat.length, 1));
        } else if (event.key === 'Enter') {
            run(current);
        }
    };

    return (
        <div
            className="fixed inset-0 z-[70] flex items-start justify-center bg-[rgba(20,12,8,.45)] px-4 pt-[9vh]"
            onClick={onClose}
            role="presentation"
        >
            <div
                role="dialog"
                aria-label="Search or do"
                className="flex max-h-[80vh] w-full max-w-[640px] flex-col overflow-hidden rounded-xl border border-line bg-surface shadow-float"
                onClick={(event) => event.stopPropagation()}
            >
                <div className="flex items-center gap-3 border-b border-line px-4">
                    <Icon name="search" className="size-4 text-ink-muted" />
                    <input
                        autoFocus
                        aria-label="Search actions"
                        placeholder="What do you want to do?"
                        autoComplete="off"
                        value={query}
                        onChange={(event) => {
                            setQuery(event.target.value);
                            setActive(0);
                        }}
                        onKeyDown={onKeyDown}
                        className="h-[54px] min-w-0 flex-1 border-0 bg-transparent text-base text-ink outline-none"
                    />
                    {workspace && <span className="text-xs text-ink-muted max-sm:hidden">{workspace.name}</span>}
                    <Kbd>esc</Kbd>
                </div>
                <div className="min-h-0 flex-1 overflow-auto p-1.5">
                    {shown.map((group) => (
                        <Fragment key={group.title}>
                            <div className="px-2.5 pt-2.5 pb-1 text-xs font-semibold text-ink-muted">
                                {group.title}
                                {group.title === 'Waiting on you' && <span className="font-normal"> · now</span>}
                            </div>
                            {group.commands.map((command) => {
                                const index = flat.indexOf(command);
                                const on = command === current;

                                return (
                                    <div
                                        key={`${group.title}-${command.label}-${command.detail}`}
                                        className={`rounded-control ${on ? 'bg-fill' : ''}`}
                                    >
                                        <button
                                            type="button"
                                            onClick={() => run(command)}
                                            onMouseEnter={() => setActive(index)}
                                            className="flex min-h-11 w-full cursor-pointer items-center gap-3 border-0 bg-transparent px-2.5 py-1.5 text-left text-ink"
                                        >
                                            <span
                                                className={`grid size-7 shrink-0 place-items-center rounded-full text-bubble-ink ${command.tone ?? 'bg-fill'}`}
                                            >
                                                <Icon name={command.icon ?? 'search'} className="size-3.5" />
                                            </span>
                                            <span className="min-w-0 flex-1">
                                                <Highlight text={command.label} words={words} />
                                                {command.detail && (
                                                    <span className="block truncate text-xs text-ink-muted">
                                                        {command.detail}
                                                    </span>
                                                )}
                                            </span>
                                            <span className="flex shrink-0 items-center gap-1.5 text-xs text-ink-muted">
                                                {command.hint}
                                                {on && <Kbd>↵</Kbd>}
                                            </span>
                                        </button>
                                        {on && command.choices && (
                                            <div className="flex flex-wrap items-center gap-1.5 px-2.5 pb-2.5 pl-[50px]">
                                                {command.choices.map((choice, i) => (
                                                    <button
                                                        key={choice.label}
                                                        type="button"
                                                        onClick={() => {
                                                            onClose();
                                                            choice.run();
                                                        }}
                                                        className={`h-7 cursor-pointer rounded-full border px-2.5 text-ui font-semibold ${i === 0 ? 'border-primary bg-primary text-primary-ink' : 'border-line bg-surface text-ink hover:bg-page'}`}
                                                    >
                                                        {choice.label}
                                                    </button>
                                                ))}
                                                <span className="text-xs text-ink-muted">
                                                    Customers aren’t notified.
                                                </span>
                                            </div>
                                        )}
                                    </div>
                                );
                            })}
                        </Fragment>
                    ))}
                    {flat.length === 0 && (
                        <p className="m-0 px-3 py-4 text-ink-muted">
                            {typed.length >= 2 && base && !found ? 'Searching…' : 'Nothing matches.'}
                        </p>
                    )}
                </div>
                <div className="flex flex-wrap items-center gap-1.5 border-t border-line bg-page px-4 py-2 text-xs text-ink-muted">
                    <Kbd>↑</Kbd>
                    <Kbd>↓</Kbd> Move <span className="w-2" />
                    <Kbd>↵</Kbd> Run <span className="w-2" />
                    <Kbd>esc</Kbd> {query ? 'Back' : 'Close'}
                    <span className="ml-auto max-sm:hidden">
                        Type a page name to go there{base && ' · # conversation · @ contact'}
                    </span>
                </div>
            </div>
        </div>
    );
}

function Highlight({ text, words }: { text: string; words: string }) {
    const at = words ? text.toLowerCase().indexOf(words) : -1;

    if (at < 0) {
        return <span className="block truncate text-sm font-medium">{text}</span>;
    }

    return (
        <span className="block truncate text-sm font-medium">
            {text.slice(0, at)}
            <b className="font-bold underline decoration-primary decoration-2 underline-offset-2">
                {text.slice(at, at + words.length)}
            </b>
            {text.slice(at + words.length)}
        </span>
    );
}
