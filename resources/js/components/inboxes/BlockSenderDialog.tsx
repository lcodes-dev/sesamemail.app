import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';
import Field from '@/components/ui/Field';
import RadioCards from '@/components/ui/RadioCards';
import { useWorkspace } from '@/lib/hooks';

type Scope = 'address' | 'domain';

export default function BlockSenderDialog({
    conversationId,
    email,
    onClose,
}: {
    conversationId: string;
    email: string;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const [scope, setScope] = useState<Scope>('address');
    const domain = email.includes('@') ? email.slice(email.lastIndexOf('@') + 1) : email;
    const pattern = scope === 'address' ? email : `@${domain}`;
    const form = useForm({
        pattern,
        kind: 'block',
        reason: '',
        conversation_id: conversationId,
    });

    const submit = () => {
        form.transform(() => ({ ...form.data, pattern, kind: 'block', conversation_id: conversationId }));
        form.post(`${base}/sender-rules`, {
            preserveScroll: true,
            onSuccess: onClose,
        });
    };

    return (
        <Dialog
            title="Block sender?"
            lead="This conversation moves to Spam, and future mail from this sender won’t reach your inboxes."
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="danger" disabled={form.processing} onClick={submit}>
                        Block sender
                    </Button>
                </>
            }
        >
            <RadioCards<Scope>
                name="block-scope"
                value={scope}
                onChange={setScope}
                options={[
                    {
                        value: 'address',
                        title: <span className="font-mono">{email}</span>,
                        description: 'Block only this email address.',
                    },
                    {
                        value: 'domain',
                        title: <span className="font-mono">@{domain}</span>,
                        description: `Block everyone at ${domain}.`,
                    },
                ]}
            />
            {form.errors.pattern && (
                <p role="alert" className="m-0 text-ui text-bad">
                    {form.errors.pattern}
                </p>
            )}
            <Field
                label="Reason"
                placeholder="Optional — why are you blocking them?"
                maxLength={255}
                value={form.data.reason}
                onChange={(event) => form.setData('reason', event.target.value)}
                error={form.errors.reason}
            />
        </Dialog>
    );
}
