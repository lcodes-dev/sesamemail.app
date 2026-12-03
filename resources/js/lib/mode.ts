import { useEffect, useState } from 'react';

export type Mode = 'light' | 'dark';

const system = () => matchMedia('(prefers-color-scheme: dark)');

function current(): Mode {
    return document.documentElement.dataset.mode === 'dark' ? 'dark' : 'light';
}

function apply(mode: Mode) {
    document.documentElement.dataset.mode = mode;
    window.dispatchEvent(new Event('modechange'));
}

export function toggleMode() {
    const next = current() === 'dark' ? 'light' : 'dark';
    localStorage.setItem('mode', next);
    apply(next);
}

export function useMode() {
    const [mode, setMode] = useState<Mode>('light');

    useEffect(() => {
        const sync = () => setMode(current());
        const follow = (event: MediaQueryListEvent) => {
            if (!localStorage.getItem('mode')) {
                apply(event.matches ? 'dark' : 'light');
            }
        };

        sync();
        window.addEventListener('modechange', sync);
        system().addEventListener('change', follow);

        return () => {
            window.removeEventListener('modechange', sync);
            system().removeEventListener('change', follow);
        };
    }, []);

    return mode;
}
