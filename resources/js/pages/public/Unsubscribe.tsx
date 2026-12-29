import { Link } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import PublicLayout from '@/layouts/PublicLayout';
import type { MemberStatus } from '@/types';

interface Props {
    list: string;
    email: string;
    status: MemberStatus;
    /** Emails another app sends have none. */
    preferences_url: string | null;
}

export default function Unsubscribe({ list, email, status, preferences_url }: Props) {
    const [done, setDone] = useState(status === 'unsubscribed');
    const [processing, setProcessing] = useState(false);
    const unsubscribe = async () => {
        setProcessing(true);
        const response = await fetch(window.location.href, { method: 'POST' });
        setProcessing(false);
        setDone(response.ok);
    };

    return (
        <PublicLayout title={`Unsubscribe from ${list}`}>
            <Card>
                <div className="flex flex-col gap-3">
                    <h1 className="m-0 text-2xl">{list}</h1>
                    {done ? (
                        <p className="m-0 text-ink-muted">{email} won’t get these emails any more.</p>
                    ) : (
                        <>
                            <p className="m-0 text-ink-muted">
                                Stop sending {list} to {email}?
                            </p>
                            <div>
                                <Button onClick={unsubscribe} disabled={processing}>
                                    Unsubscribe
                                </Button>
                            </div>
                        </>
                    )}
                    {preferences_url && (
                        <Link href={preferences_url} className="text-ui">
                            Choose which emails you get
                        </Link>
                    )}
                </div>
            </Card>
        </PublicLayout>
    );
}
