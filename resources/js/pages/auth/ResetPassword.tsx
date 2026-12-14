import { Form, Link } from '@inertiajs/react';

import Button, { ButtonLink } from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import AuthLayout from '@/layouts/AuthLayout';

interface Props {
    action: string;
    token?: string;
    email: string;
    expired: boolean;
}

export default function ResetPassword({ action, token, email, expired }: Props) {
    if (expired) {
        return (
            <AuthLayout title="This link has expired" lead="Reset links work once, for 60 minutes. Ask for a new one.">
                <ButtonLink href="/forgot-password" className="w-full">
                    Send a new link
                </ButtonLink>
            </AuthLayout>
        );
    }

    return (
        <AuthLayout title="Choose a new password" note={<Link href="/login">Back to log in</Link>}>
            <Form action={action} method="post" className="flex flex-col gap-3">
                {({ errors, processing }) => (
                    <>
                        {token && <input type="hidden" name="token" value={token} />}
                        <Field
                            label="Email"
                            name="email"
                            type="email"
                            autoComplete="username"
                            value={email}
                            readOnly
                            error={errors.email}
                        />
                        <Field
                            label="New password"
                            name="password"
                            type="password"
                            autoComplete="new-password"
                            required
                            autoFocus
                            error={errors.password}
                        />
                        <Field
                            label="Confirm new password"
                            name="password_confirmation"
                            type="password"
                            autoComplete="new-password"
                            required
                        />
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Save password
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
