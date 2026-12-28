import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import { useWorkspace } from '@/lib/hooks';
import type { SenderOption } from '@/types';

/** Makes a list without leaving the page that needs one. New people confirm by email, as on any new list. */
export default function CreateList({
    senders,
    startOpen = false,
    onCreated,
}: {
    senders: SenderOption[];
    startOpen?: boolean;
    onCreated: (id: string) => void;
}) {
    const { base } = useWorkspace();
    const [open, setOpen] = useState(startOpen);
    const [name, setName] = useState('');
    const [problem, setProblem] = useState<string>();
    const [saving, setSaving] = useState(false);
    const from = senders.find((sender) => sender.verified && sender.addresses.length > 0)?.addresses[0];
    const create = () =>
        router.post(
            `${base}/contact-lists`,
            { name, double_opt_in: true, from_address: from ?? null, in_place: true },
            {
                preserveScroll: true,
                preserveState: true,
                onStart: () => setSaving(true),
                onFinish: () => setSaving(false),
                onError: (errors) => setProblem(Object.values(errors)[0]),
                onFlash: ({ list_id }) => {
                    if (list_id) {
                        setOpen(false);
                        setName('');
                        onCreated(list_id);
                    }
                },
            },
        );

    if (!from) {
        return (
            <Link href={`${base}/identities`} className="text-ui font-semibold text-ink">
                Verify a sender to create a list
            </Link>
        );
    }
    if (!open) {
        return (
            <button
                type="button"
                onClick={() => setOpen(true)}
                className="cursor-pointer self-start border-0 bg-transparent p-0 text-ui font-semibold text-ink underline"
            >
                Create a list
            </button>
        );
    }

    return (
        <div className="flex items-start gap-2">
            <div className="min-w-0 flex-1">
                <Field
                    label="Name of the new list"
                    placeholder="Newsletter"
                    autoFocus
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    onKeyDown={(event) => {
                        if (event.key === 'Enter') {
                            event.preventDefault();
                            create();
                        }
                    }}
                    error={problem}
                />
            </div>
            <Button className="mt-[26px] h-10" disabled={saving || name.trim() === ''} onClick={create}>
                Create
            </Button>
        </div>
    );
}
