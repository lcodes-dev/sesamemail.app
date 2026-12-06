import { useForm } from '@inertiajs/react';

import Button from '@/components/Button';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';

export default function RequestProductionAccess({
    region,
    base,
    onClose,
}: {
    region: string;
    base: string;
    onClose: () => void;
}) {
    const form = useForm({
        region,
        mail_type: 'transactional',
        website_url: '',
        use_case: '',
        contacts: '',
        follows_aws_policy: false,
        handles_bounces: false,
    });
    const submit = () => {
        form.transform((data) => ({
            ...data,
            contacts: data.contacts
                .split(/[\s,]+/)
                .map((contact) => contact.trim())
                .filter(Boolean),
        }));
        form.post(`${base}/production-access-requests`, { onSuccess: onClose, preserveScroll: true });
    };
    const errors = form.errors as Record<string, string | undefined>;
    const contactError = Object.entries(errors).find(([key]) => key.startsWith('contacts'))?.[1];

    return (
        <Drawer
            title={`Request production access in ${region}`}
            description="AWS support reviews the request, usually within a day. Out of the sandbox you can send to anyone, within your quota."
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Send request
                    </Button>
                </>
            }
        >
            {errors.region && <p className="text-xs text-bad">{errors.region}</p>}
            <div className="flex flex-col gap-1.5">
                <span className="text-[12.5px] font-medium">Mail type</span>
                <div className="flex gap-2">
                    {(['transactional', 'marketing'] as const).map((type) => (
                        <Button
                            key={type}
                            variant={form.data.mail_type === type ? 'primary' : 'secondary'}
                            onClick={() => form.setData('mail_type', type)}
                        >
                            {type === 'transactional' ? 'Transactional' : 'Marketing'}
                        </Button>
                    ))}
                </div>
            </div>
            <Field
                label="Website URL"
                type="url"
                placeholder="https://acme.io"
                value={form.data.website_url}
                onChange={(event) => form.setData('website_url', event.target.value)}
                error={errors.website_url}
            />
            <label className="flex flex-col gap-1.5">
                <span className="text-[12.5px] font-medium">Use case</span>
                <textarea
                    rows={5}
                    className={`rounded-lg border bg-surface px-3 py-2 text-sm outline-none focus:border-primary ${errors.use_case ? 'border-bad' : 'border-line'}`}
                    placeholder="What you send, to whom, how recipients opt in, and how you handle bounces and complaints."
                    value={form.data.use_case}
                    onChange={(event) => form.setData('use_case', event.target.value)}
                />
                <span className={`text-xs ${errors.use_case ? 'text-bad' : 'text-ink-muted'}`}>
                    {errors.use_case ?? `${form.data.use_case.length} / 60 characters minimum`}
                </span>
            </label>
            <Field
                label="Additional contacts (optional)"
                placeholder="ops@acme.io, cto@acme.io"
                value={form.data.contacts}
                onChange={(event) => form.setData('contacts', event.target.value)}
                error={contactError}
                hint="AWS emails these addresses about the review."
            />
            {(
                [
                    [
                        'follows_aws_policy',
                        'I only send to recipients who asked for my email, as the AWS Acceptable Use Policy requires.',
                    ],
                    [
                        'handles_bounces',
                        'I stop sending to addresses that bounce or complain. Sesame suppresses them automatically.',
                    ],
                ] as const
            ).map(([field, label]) => (
                <label key={field} className="flex items-start gap-2 text-[13px]">
                    <input
                        type="checkbox"
                        className="mt-0.5"
                        checked={form.data[field]}
                        onChange={(event) => form.setData(field, event.target.checked)}
                    />
                    <span>
                        {label}
                        {errors[field] && <span className="block text-xs text-bad">{errors[field]}</span>}
                    </span>
                </label>
            ))}
        </Drawer>
    );
}
