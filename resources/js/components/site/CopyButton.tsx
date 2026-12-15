import { useState } from 'react';

import HeroIcon from './HeroIcon';

// CopyButton copies the code sample it sits above.
export function CopyButton() {
    const [copied, setCopied] = useState(false);

    function copy(event: React.MouseEvent<HTMLButtonElement>) {
        const code = event.currentTarget.closest('.code')?.querySelector('pre')?.textContent ?? '';
        void navigator.clipboard.writeText(code).then(() => {
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
        });
    }

    return (
        <button type="button" className="copy" onClick={copy}>
            <HeroIcon name={copied ? 'check' : 'clipboard-document'} variant="micro" />
            {copied ? 'Copied' : 'Copy'}
        </button>
    );
}
