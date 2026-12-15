import { useEffect, useRef, useState } from 'react';

import HeroIcon from './HeroIcon';

// CopyButton copies the code sample it sits above.
export function CopyButton() {
    const [copied, setCopied] = useState(false);
    const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

    useEffect(() => {
        return () => {
            if (timer.current) {
                clearTimeout(timer.current);
            }
        };
    }, []);

    function copy(event: React.MouseEvent<HTMLButtonElement>) {
        const code = event.currentTarget.closest('.code')?.querySelector('pre')?.textContent ?? '';
        void navigator.clipboard
            .writeText(code)
            .then(() => {
                setCopied(true);
                if (timer.current) {
                    clearTimeout(timer.current);
                }
                timer.current = setTimeout(() => setCopied(false), 1500);
            })
            .catch(() => {});
    }

    return (
        <button type="button" className="copy" onClick={copy}>
            <HeroIcon name={copied ? 'check' : 'clipboard-document'} variant="micro" />
            {copied ? 'Copied' : 'Copy'}
        </button>
    );
}
