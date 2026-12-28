import { Form, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Turnstile from '@/components/Turnstile';
import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import type { PublicForm } from '@/types';

export interface Answers {
    email: string;
    name: string;
    fields: Record<string, string | null> | null;
}

interface Props {
    form: PublicForm;
    answers?: Answers;
    done?: boolean;
    siteKey: string;
    /** Puts the button beside the email, for a band under other content. */
    compact?: boolean;
}

export default function SignupFields({ form, answers, done = false, siteKey, compact = false }: Props) {
    const [attempt, setAttempt] = useState(0);
    const email = usePage().flash.signed_up;
    const { settings } = form;

    if (done || email) {
        return (
            <p role="status" className="m-0">
                {form.confirms
                    ? `Check ${email ?? 'your inbox'} and click the link to confirm.`
                    : settings.success || 'You’re on the list.'}
            </p>
        );
    }

    return (
        <Form
            action={`/f/${form.id}/signups`}
            method="post"
            options={{ preserveScroll: true }}
            onFinish={() => setAttempt((attempt) => attempt + 1)}
            className="flex flex-col gap-3"
        >
            {({ errors, processing }) => (
                <>
                    <div className="flex items-start gap-2">
                        <div className="min-w-0 flex-1">
                            <Field
                                label="Email"
                                name="email"
                                type="email"
                                autoComplete="email"
                                required
                                defaultValue={answers?.email}
                                error={errors.email}
                            />
                        </div>
                        {compact && (
                            <Button type="submit" className="mt-[26px] h-10" disabled={processing}>
                                Subscribe
                            </Button>
                        )}
                    </div>
                    {settings.ask_name && (
                        <Field label="Name" name="name" autoComplete="name" defaultValue={answers?.name} />
                    )}
                    {settings.fields.map((field) => (
                        <Field
                            key={field.key}
                            label={field.label}
                            name={`fields[${field.key}]`}
                            defaultValue={answers?.fields?.[field.key] ?? ''}
                        />
                    ))}
                    <div className="hidden" aria-hidden>
                        <input type="text" name="website" tabIndex={-1} autoComplete="off" />
                    </div>
                    {siteKey && (
                        <Turnstile siteKey={siteKey} attempt={attempt} error={errors['cf-turnstile-response']} />
                    )}
                    {!compact && (
                        <div>
                            <Button type="submit" disabled={processing}>
                                Subscribe
                            </Button>
                        </div>
                    )}
                    {settings.consent && <p className="m-0 text-xs text-ink-muted">{settings.consent}</p>}
                </>
            )}
        </Form>
    );
}
