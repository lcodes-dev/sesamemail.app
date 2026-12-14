import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import PublicLayout from '@/layouts/PublicLayout';
import type { MemberStatus } from '@/types';

interface Props {
    list: string;
    email: string;
    status: MemberStatus;
}

export default function Confirmation({ list, email, status }: Props) {
    const [processing, setProcessing] = useState(false);
    const confirm = () =>
        router.post(
            window.location.href,
            {},
            { onStart: () => setProcessing(true), onFinish: () => setProcessing(false) },
        );

    return (
        <PublicLayout title={`Join ${list}`}>
            <Card>
                <div className="flex flex-col gap-3">
                    <h1 className="m-0 text-2xl">{list}</h1>
                    {status === 'pending' ? (
                        <>
                            <p className="m-0 text-ink-muted">Confirm that {email} wants to get these emails.</p>
                            <div>
                                <Button onClick={confirm} disabled={processing}>
                                    Yes, subscribe me
                                </Button>
                            </div>
                        </>
                    ) : status === 'subscribed' ? (
                        <p className="m-0 text-ink-muted">You’re subscribed with {email}. Thanks for confirming.</p>
                    ) : (
                        <p className="m-0 text-ink-muted">{email} left this list, so there’s nothing to confirm.</p>
                    )}
                </div>
            </Card>
        </PublicLayout>
    );
}
