import { useForm } from '@inertiajs/react';

import Button from '@/components/Button';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';

export interface Draft {
    mail_type: MailType;
    domain: string | null;
    use_case: string;
}

type MailType = 'transactional' | 'marketing' | 'both';

const mailTypes: [MailType, string][] = [
    ['transactional', 'Transactional'],
    ['marketing', 'Marketing'],
    ['both', 'Both'],
];

export default function RequestProductionAccess({
    region,
    base,
    draft,
    onClose,
}: {
    region: string;
    base: string;
    draft: Draft;
    onClose: () => void;
}) {
    const form = useForm({
        region,
        mail_type: draft.mail_type,
        website_url: draft.domain ? `https://${draft.domain}` : '',
        use_case: draft.use_case,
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
                <div className="grid grid-cols-3 gap-1 rounded-[10px] bg-fill p-1">
                    {mailTypes.map(([type, label]) => (
                        <button
                            key={type}
                            type="button"
                            aria-pressed={form.data.mail_type === type}
                            onClick={() => form.setData('mail_type', type)}
                            className="h-8 cursor-pointer rounded-lg border-0 bg-transparent text-[13px] font-semibold text-ink-muted aria-pressed:bg-surface aria-pressed:text-ink aria-pressed:shadow-card"
                        >
                            {label}
                        </button>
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
                hint={draft.domain && `From your verified domain ${draft.domain}`}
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
                    {errors.use_case ?? 'Drafted from what you already send. Edit it to match how you work.'}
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
