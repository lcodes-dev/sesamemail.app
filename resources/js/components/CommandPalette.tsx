import { useEffect, useState } from 'react';

export interface Command {
    label: string;
    hint: 'open' | 'do';
    run: () => void;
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

export default function CommandPalette({ commands, onClose }: { commands: Command[]; onClose: () => void }) {
    const [query, setQuery] = useState('');
    const [active, setActive] = useState(0);
    const matches = commands.filter((command) => command.label.toLowerCase().includes(query.toLowerCase()));

    const run = (command: Command | undefined) => {
        if (command) {
            onClose();
            command.run();
        }
    };

    const onKeyDown = (event: React.KeyboardEvent) => {
        if (event.key === 'Escape') {
            onClose();
        } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault();
            const step = event.key === 'ArrowDown' ? 1 : -1;
            setActive((active + step + matches.length) % Math.max(matches.length, 1));
        } else if (event.key === 'Enter') {
            run(matches[active]);
        }
    };

    return (
        <div
            className="fixed inset-0 z-[70] flex items-start justify-center bg-[rgba(20,12,8,.45)] px-4 pt-[12vh]"
            onClick={onClose}
            role="presentation"
        >
            <div
                role="dialog"
                aria-label="Actions"
                className="w-full max-w-[560px] overflow-hidden rounded-xl border border-line bg-surface shadow-float"
                onClick={(event) => event.stopPropagation()}
            >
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
                    className="h-[50px] w-full border-0 border-b border-line bg-transparent px-4 text-base text-ink outline-none"
                />
                <div className="max-h-[50vh] overflow-auto py-1">
                    {matches.map((command, index) => (
                        <button
                            key={command.label}
                            type="button"
                            onClick={() => run(command)}
                            onMouseEnter={() => setActive(index)}
                            className={`flex min-h-10 w-full cursor-pointer items-center border-0 px-4 py-2 text-left font-medium text-ink ${index === active ? 'bg-fill' : 'bg-transparent'}`}
                        >
                            {command.label}
                            <small className="ml-auto text-xs text-ink-muted">{command.hint}</small>
                        </button>
                    ))}
                    {matches.length === 0 && <p className="m-0 px-4 py-3 text-ink-muted">Nothing matches.</p>}
                </div>
            </div>
        </div>
    );
}
