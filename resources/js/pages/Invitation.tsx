import { Form, Link } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import Pill from '@/components/ui/Pill';
import AuthLayout from '@/layouts/AuthLayout';
import { day } from '@/lib/format';
import { roleNames } from '@/lib/roles';
import type { WorkspaceRole } from '@/types';

interface Props {
    token: string;
    workspace: string;
    email: string;
    role: WorkspaceRole;
    inviter: string | null;
    expires_at: string | null;
    new_account: boolean;
}

export default function Invitation({ token, workspace, email, role, inviter, expires_at, new_account }: Props) {
    return (
        <AuthLayout
            title={`Join ${workspace} on Sesame`}
            lead={
                <>
                    <b>{inviter ?? 'Someone'}</b> invited you to <b>{workspace}</b> as{' '}
                    <Pill tone="neutral">{roleNames[role]}</Pill>
                </>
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
                            className="bg-fill text-ink-muted"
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
                            hint={
                                new_account ? (
                                    'At least 12 characters.'
                                ) : (
                                    <Link href="/forgot-password">Forgot your password?</Link>
                                )
                            }
                        />
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            {new_account ? `Join ${workspace}` : 'Log in to accept'}
                        </Button>
                    </>
                )}
            </Form>
            {expires_at && (
                <p className="m-0 text-center text-xs text-ink-muted">This invitation expires on {day(expires_at)}.</p>
            )}
        </AuthLayout>
    );
}
