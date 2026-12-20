import { useEffect, useRef } from 'react';

declare global {
    interface Window {
        turnstile?: {
            render: (container: HTMLElement, options: { sitekey: string; theme?: 'auto' }) => string;
            remove: (widgetId: string) => void;
        };
    }
}

const scriptURL = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
let loading: Promise<void> | null = null;

function loadTurnstile() {
    loading ??= new Promise((resolve, reject) => {
        const script = document.createElement('script');
        script.src = scriptURL;
        script.async = true;
        script.onload = () => resolve();
        script.onerror = () => {
            loading = null;
            reject(new Error('Turnstile failed to load'));
        };
        document.head.appendChild(script);
    });

    return loading;
}

// Turnstile shows Cloudflare's bot check and puts its token in a hidden cf-turnstile-response field of the
// surrounding form. A token works once, so change `attempt` after each submit to get a fresh one.
export default function Turnstile({ siteKey, attempt, error }: { siteKey: string; attempt: number; error?: string }) {
    const container = useRef<HTMLDivElement>(null);

    useEffect(() => {
        let widget: string | undefined;
        let cancelled = false;
        loadTurnstile()
            .then(() => {
                if (!cancelled && container.current && window.turnstile) {
                    widget = window.turnstile.render(container.current, { sitekey: siteKey, theme: 'auto' });
                }
            })
            .catch(() => {});

        return () => {
            cancelled = true;
            if (widget) {
                window.turnstile?.remove(widget);
            }
        };
    }, [siteKey, attempt]);

    return (
        <div className="flex flex-col gap-1.5">
            <div ref={container} className="min-h-[65px]" />
            {error && <span className="text-xs text-bad">{error}</span>}
        </div>
    );
}
