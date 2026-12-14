import { Form, usePage } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import AuthLayout from '@/layouts/AuthLayout';

export default function Setup() {
    const { saas_enabled } = usePage().props;

    return (
        <AuthLayout
            title="Set up Sesame"
            lead={
                saas_enabled
                    ? 'Create the platform owner account. Workspaces are created by customers when they sign up.'
                    : 'Create your account and the workspace your team sends from. You can invite others later.'
            }
            note="First run"
        >
            <Form action="/setup" method="post" className="flex flex-col gap-3">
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
                            required
                            error={errors.password}
                        />
                        <Field
                            label="Confirm password"
                            name="password_confirmation"
                            type="password"
                            autoComplete="new-password"
                            required
                        />
                        {!saas_enabled && (
                            <Field
                                label="Workspace name"
                                name="workspace"
                                placeholder="Acme"
                                hint="Usually your company or product. Defaults to your name."
                                error={errors.workspace}
                            />
                        )}
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Create account
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
