import { Form, Link } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import AuthLayout from '@/layouts/AuthLayout';

export default function ForgotPassword() {
    return (
        <AuthLayout
            title="Reset your password"
            lead="Enter the email you log in with and we'll send you a link to choose a new password."
            note={<Link href="/login">Back to log in</Link>}
        >
            <Form action="/forgot-password" method="post" className="flex flex-col gap-3">
                {({ errors, processing }) => (
                    <>
                        <Field
                            label="Email"
                            name="email"
                            type="email"
                            autoComplete="username"
                            required
                            autoFocus
                            error={errors.email}
                        />
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Send reset link
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
