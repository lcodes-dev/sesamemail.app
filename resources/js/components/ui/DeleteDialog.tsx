import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';

/** Asks before deleting what's at path. When the server refuses, it closes and the page shows why. */
export default function DeleteDialog({
    title,
    lead,
    path,
    onClose,
}: {
    title: string;
    lead: string;
    path: string;
    onClose: () => void;
}) {
    const [deleting, setDeleting] = useState(false);

    return (
        <Dialog
            title={title}
            lead={lead}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button
                        variant="danger"
                        disabled={deleting}
                        onClick={() => router.delete(path, { onStart: () => setDeleting(true), onFinish: onClose })}
                    >
                        Delete
                    </Button>
                </>
            }
        />
    );
}
