import { Form, Link } from '@inertiajs/react';

import Button from '@/components/Button';
import Field from '@/components/Field';
import AuthLayout from '@/layouts/AuthLayout';

interface Props {
    token: string;
    workspace: string;
    email: string;
    new_account: boolean;
}

export default function Invitation({ token, workspace, email, new_account }: Props) {
    return (
        <AuthLayout
            title={`Join ${workspace}`}
            lead={
                new_account
                    ? 'Choose your name and a password to finish creating your account.'
                    : 'Enter your password to accept the invitation.'
            }
        >
            <Form action={`/invitations/${token}`} method="post" className="flex flex-col gap-3">
                {({ errors, processing }) => (
                    <>
                        <Field
                            label="Email"
                            type="email"
                            autoComplete="username"
                            value={email}
                            readOnly
                            error={errors.email}
                        />
                        {new_account && (
                            <Field
                                label="Your name"
                                name="name"
                                autoComplete="name"
                                required
                                autoFocus
                                error={errors.name}
                            />
                        )}
                        <Field
                            label="Password"
                            name="password"
                            type="password"
                            autoComplete={new_account ? 'new-password' : 'current-password'}
                            required
                            autoFocus={!new_account}
                            error={errors.password}
                            hint={!new_account && <Link href="/forgot-password">Forgot your password?</Link>}
                        />
                        {new_account && (
                            <Field
                                label="Confirm password"
                                name="password_confirmation"
                                type="password"
                                autoComplete="new-password"
                                required
                            />
                        )}
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Accept invitation
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
