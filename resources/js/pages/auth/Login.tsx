import { Form, Link, usePage } from '@inertiajs/react';

import Button from '@/components/Button';
import Field from '@/components/Field';
import AuthLayout from '@/layouts/AuthLayout';

export default function Login() {
    const { saas_enabled } = usePage().props;

    return (
        <AuthLayout
            title="Log in"
            lead="Welcome back to Sesame."
            footer={
                saas_enabled && (
                    <>
                        New to Sesame? <Link href="/register">Create an account</Link>
                    </>
                )
            }
        >
            <Form action="/login" method="post" resetOnError={['password']} className="flex flex-col gap-3">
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
                        <Field
                            label="Password"
                            name="password"
                            type="password"
                            autoComplete="current-password"
                            required
                            error={errors.password}
                            hint={<Link href="/forgot-password">Forgot your password?</Link>}
                        />
                        <label className="flex items-center gap-2 text-[13px] text-ink-soft">
                            <input type="checkbox" name="remember" value="1" />
                            Keep me logged in
                        </label>
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Log in
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
