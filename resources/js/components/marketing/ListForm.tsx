import { useForm } from '@inertiajs/react';

import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField } from '@/components/ui/Field';
import { useWorkspace } from '@/lib/hooks';
import type { ContactList, SenderOption } from '@/types';

interface Props {
    list?: ContactList;
    senders: SenderOption[];
    onClose: () => void;
}

export default function ListForm({ list, senders, onClose }: Props) {
    const { base } = useWorkspace();
    const form = useForm({
        name: list?.name ?? '',
        description: list?.description ?? '',
        double_opt_in: list?.double_opt_in ?? true,
        from_address: list?.from_address ?? '',
    });
    const addresses = senders.filter((sender) => sender.verified).flatMap((sender) => sender.addresses);
    const submit = () => {
        form.transform((data) => ({
            ...data,
            description: data.description || null,
            from_address: data.from_address || null,
        }));
        if (list) {
            form.put(`${base}/contact-lists/${list.id}`, { onSuccess: onClose });
        } else {
            form.post(`${base}/contact-lists`, { onSuccess: onClose });
        }
    };

    return (
        <FormDrawer
            title={list ? 'List settings' : 'New list'}
            onClose={onClose}
            onSubmit={submit}
            submitLabel={list ? 'Save' : 'Create list'}
            submitting={form.processing}
        >
            <Field
                label="Name"
                placeholder="Product news"
                autoFocus
                value={form.data.name}
                onChange={(event) => form.setData('name', event.target.value)}
                error={form.errors.name}
            />
            <Field
                label="Description"
                placeholder="Shown on the preference page"
                value={form.data.description}
                onChange={(event) => form.setData('description', event.target.value)}
                error={form.errors.description}
            />
            <CheckboxField
                label="Ask new contacts to confirm"
                description="They get an email with a link and join once they click it."
                checked={form.data.double_opt_in}
                onChange={(event) => form.setData('double_opt_in', event.target.checked)}
                error={form.errors.double_opt_in}
            />
            <Field
                label="Confirmation emails come from"
                placeholder="hello@acme.io"
                list="list-senders"
                mono
                value={form.data.from_address}
                onChange={(event) => form.setData('from_address', event.target.value)}
                error={form.errors.from_address}
                hint="Any address at a verified domain, or a verified address."
            />
            <datalist id="list-senders">
                {addresses.map((address) => (
                    <option key={address} value={address} />
                ))}
            </datalist>
        </FormDrawer>
    );
}
