import { useEffect, useRef, useState } from 'react';

interface Item {
    label: string;
    onSelect: () => void;
    danger?: boolean;
}

export default function Menu({ label, items }: { label: string; items: Item[] }) {
    const button = useRef<HTMLButtonElement>(null);
    const [position, setPosition] = useState<{ top: number; right: number } | null>(null);

    useEffect(() => {
        if (!position) {
            return;
        }
        const close = () => setPosition(null);
        window.addEventListener('click', close);
        window.addEventListener('scroll', close, true);
        return () => {
            window.removeEventListener('click', close);
            window.removeEventListener('scroll', close, true);
        };
    }, [position]);

    const toggle = (event: React.MouseEvent) => {
        event.stopPropagation();
        const rect = button.current?.getBoundingClientRect();
        setPosition(position || !rect ? null : { top: rect.bottom + 4, right: window.innerWidth - rect.right });
    };

    return (
        <>
            <button
                ref={button}
                type="button"
                aria-label={label}
                title={label}
                aria-expanded={position !== null}
                onClick={toggle}
                className="inline-grid size-9 cursor-pointer place-items-center rounded-control border-0 bg-transparent text-lg text-ink-muted hover:bg-fill"
            >
                ⋯
            </button>
            {position && (
                <div
                    role="menu"
                    style={position}
                    className="fixed z-30 flex min-w-36 flex-col rounded-[10px] border border-line bg-surface p-1 text-left shadow-float"
                >
                    {items.map((item) => (
                        <button
                            key={item.label}
                            type="button"
                            role="menuitem"
                            onClick={item.onSelect}
                            className={`cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-[13px] font-semibold hover:bg-fill ${item.danger ? 'text-bad' : 'text-ink'}`}
                        >
                            {item.label}
                        </button>
                    ))}
                </div>
            )}
        </>
    );
}
