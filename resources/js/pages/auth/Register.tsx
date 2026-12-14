import { Form, Link } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import AuthLayout from '@/layouts/AuthLayout';

export default function Register() {
    return (
        <AuthLayout
            title="Create your account"
            lead="Start sending email with Sesame."
            footer={
                <>
                    Already have an account? <Link href="/login">Log in</Link>
                </>
            }
        >
            <Form action="/register" method="post" resetOnError={['password']} className="flex flex-col gap-3">
                {({ errors, processing }) => (
                    <>
                        <Field
                            label="Your name"
                            name="name"
                            autoComplete="name"
                            required
                            autoFocus
                            error={errors.name}
                        />
                        <Field
                            label="Email"
                            name="email"
                            type="email"
                            autoComplete="email"
                            required
                            error={errors.email}
                        />
                        <Field
                            label="Password"
                            name="password"
                            type="password"
                            autoComplete="new-password"
                            minLength={12}
                            required
                            error={errors.password}
                            hint="At least 12 characters."
                        />
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Create account
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
