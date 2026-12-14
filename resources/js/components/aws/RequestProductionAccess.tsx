import { useForm } from '@inertiajs/react';

import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField, TextareaField } from '@/components/ui/Field';
import Tabs from '@/components/ui/Tabs';

export interface Draft {
    mail_type: MailType;
    domain: string | null;
    use_case: string;
}

type MailType = 'transactional' | 'marketing' | 'both';

const mailTypes: Record<MailType, string> = {
    transactional: 'Transactional',
    marketing: 'Marketing',
    both: 'Both',
};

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
        <FormDrawer
            title={`Request production access in ${region}`}
            description="AWS support reviews the request, usually within a day. Out of the sandbox you can send to anyone, within your quota."
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Send request"
            submitting={form.processing}
        >
            {errors.region && <p className="text-xs text-bad">{errors.region}</p>}
            <div className="flex flex-col gap-1.5">
                <span className="text-ui font-semibold text-ink-muted">Mail type</span>
                <Tabs
                    options={mailTypes}
                    value={form.data.mail_type}
                    onChange={(type) => form.setData('mail_type', type)}
                    fullWidth
                />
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
            <TextareaField
                label="Use case"
                rows={5}
                placeholder="What you send, to whom, how recipients opt in, and how you handle bounces and complaints."
                value={form.data.use_case}
                onChange={(event) => form.setData('use_case', event.target.value)}
                error={errors.use_case}
                hint="Drafted from what you already send. Edit it to match how you work."
            />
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
                <CheckboxField
                    key={field}
                    label={label}
                    checked={form.data[field]}
                    onChange={(event) => form.setData(field, event.target.checked)}
                    error={errors[field]}
                />
            ))}
        </FormDrawer>
    );
}
