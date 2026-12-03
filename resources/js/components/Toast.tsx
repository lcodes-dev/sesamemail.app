import { usePage } from '@inertiajs/react';
import { createContext, useCallback, useContext, useEffect, useState } from 'react';

const ToastContext = createContext<(message: string) => void>(() => {});

export function useToast() {
    return useContext(ToastContext);
}

export function ToastProvider({ children }: { children: React.ReactNode }) {
    const [message, setMessage] = useState<{ text: string; at: number } | null>(null);
    const flash = usePage().flash;

    const show = useCallback((text: string) => setMessage({ text, at: Date.now() }), []);

    useEffect(() => {
        if (typeof flash.toast === 'string') {
            show(flash.toast);
        }
    }, [flash, show]);

    useEffect(() => {
        if (!message) {
            return;
        }
        const timer = setTimeout(() => setMessage(null), 3500);
        return () => clearTimeout(timer);
    }, [message]);

    return (
        <ToastContext.Provider value={show}>
            {children}
            {message && (
                <div
                    role="status"
                    className="fixed bottom-6 left-1/2 z-60 flex max-w-[calc(100vw-40px)] -translate-x-1/2 items-center gap-2.5 rounded-[9px] bg-ink px-4 py-2.5 text-[13.5px] text-page shadow-float"
                >
                    <span className="seed h-2.5 w-2 bg-honey" />
                    {message.text}
                </div>
            )}
        </ToastContext.Provider>
    );
}
