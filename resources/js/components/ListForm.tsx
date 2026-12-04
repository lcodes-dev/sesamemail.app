import { useForm } from '@inertiajs/react';

import Button from '@/components/Button';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import { useWorkspace } from '@/lib/hooks';
import type { ContactList, SenderOption } from '@/types';

interface Props {
    list?: ContactList;
    senders: SenderOption[];
    onClose: () => void;
}

export default function ListForm({ list, senders, onClose }: Props) {
    const { base, mode } = useWorkspace();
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
        <Drawer
            title={list ? 'List settings' : 'New list'}
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        {list ? 'Save' : 'Create list'}
                    </Button>
                </>
            }
        >
            <form
                className="flex flex-col gap-3.5"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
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
                <label className="flex items-start gap-2.5 text-[13.5px]">
                    <input
                        type="checkbox"
                        className="mt-1"
                        checked={form.data.double_opt_in}
                        disabled={mode === 'tenant'}
                        onChange={(event) => form.setData('double_opt_in', event.target.checked)}
                    />
                    <span>
                        <b className="block font-semibold">Ask new contacts to confirm</b>
                        <span className="text-[12.5px] text-ink-muted">
                            {mode === 'tenant'
                                ? 'Always on for shared AWS.'
                                : 'They get an email with a link and join once they click it.'}
                        </span>
                        {form.errors.double_opt_in && (
                            <span className="block text-xs text-bad">{form.errors.double_opt_in}</span>
                        )}
                    </span>
                </label>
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
            </form>
        </Drawer>
    );
}
