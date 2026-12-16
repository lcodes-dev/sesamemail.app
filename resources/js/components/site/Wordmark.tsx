import { Link } from '@inertiajs/react';

import { SesameSeed } from '@/components/ui/primitives';

export default function Wordmark() {
    return (
        <Link className="wordmark" href="/">
            <SesameSeed className="size-7 shrink-0" />
            sesame
        </Link>
    );
}
