import { useEffect, useRef, useState } from 'react';

import Icon from '@/components/ui/Icon';

const width = 288;

/** An (i) that explains the thing next to it, so the page itself can stay short. */
export default function Info({ label, children }: { label: string; children: React.ReactNode }) {
    const button = useRef<HTMLButtonElement>(null);
    const [position, setPosition] = useState<{ top: number; left: number } | null>(null);

    useEffect(() => {
        if (!position) {
            return;
        }
        const close = () => setPosition(null);
        const closeOnEscape = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.stopPropagation();
                close();
            }
        };
        window.addEventListener('click', close);
        window.addEventListener('scroll', close, true);
        window.addEventListener('keydown', closeOnEscape, true);
        return () => {
            window.removeEventListener('click', close);
            window.removeEventListener('scroll', close, true);
            window.removeEventListener('keydown', closeOnEscape, true);
        };
    }, [position]);

    const toggle = (event: React.MouseEvent) => {
        event.preventDefault();
        event.stopPropagation();
        const rect = button.current?.getBoundingClientRect();
        setPosition(
            position || !rect
                ? null
                : { top: rect.bottom + 6, left: Math.max(8, Math.min(rect.left - 12, window.innerWidth - width - 8)) },
        );
    };

    return (
        <>
            <button
                ref={button}
                type="button"
                aria-label={`About ${label}`}
                aria-expanded={position !== null}
                onClick={toggle}
                className="inline-grid size-5 flex-none cursor-pointer place-items-center rounded-full border-0 bg-transparent p-0 align-middle text-ink-muted hover:text-ink"
            >
                <Icon name="info" className="size-3.5" />
            </button>
            {position && (
                <span
                    role="note"
                    style={{ ...position, width }}
                    onClick={(event) => event.stopPropagation()}
                    className="fixed z-[60] flex flex-col gap-2 rounded-control border border-line bg-surface px-3 py-2.5 text-left text-ui font-normal text-ink shadow-float"
                >
                    {children}
                </span>
            )}
        </>
    );
}
