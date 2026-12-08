import { Form, Link } from '@inertiajs/react';

import Button from '@/components/Button';
import AuthLayout from '@/layouts/AuthLayout';

export default function VerifyEmail({ email }: { email: string }) {
    return (
        <AuthLayout
            title="Check your email"
            lead={
                <>
                    We sent a link to <strong className="text-ink">{email}</strong>. Open it to confirm your email and
                    carry on.
                </>
            }
        >
            <Form action="/verify-email" method="post">
                {({ processing }) => (
                    <Button type="submit" variant="secondary" disabled={processing} className="w-full">
                        Resend email
                    </Button>
                )}
            </Form>
            <p className="m-0 text-center text-[13px] text-ink-muted">
                Wrong address?{' '}
                <Link href="/logout" method="delete" as="button" className="cursor-pointer font-semibold text-accent">
                    Start again
                </Link>
            </p>
        </AuthLayout>
    );
}
