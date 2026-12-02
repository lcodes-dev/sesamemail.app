import { usePage } from '@inertiajs/react';

import { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import AppLayout from '@/layouts/AppLayout';

export default function Dashboard() {
    const { user, workspace } = usePage().props;

    if (!workspace) {
        return null;
    }

    return (
        <AppLayout title="Dashboard">
            <div className="mb-[22px]">
                <h1 className="m-0">
                    {greeting()}, {user?.name.split(' ')[0]}
                </h1>
                <p className="mt-1 text-ink-muted">Nothing is sending yet.</p>
            </div>

            {workspace.mode === 'byo' ? (
                <Card
                    title="Connect your AWS account"
                    description="Sesame provisions SES in your own account: identities, DKIM, configuration sets and event delivery. It takes a few minutes."
                    footer={
                        <ButtonLink href={`/w/${workspace.slug}/aws-connections/create`}>Start onboarding</ButtonLink>
                    }
                />
            ) : (
                <Card
                    title="Your sending is being set up"
                    description="Your workspace runs on the platform's SES account. You'll be able to add domains once provisioning finishes."
                />
            )}
        </AppLayout>
    );
}

function greeting() {
    const hour = new Date().getHours();

    if (hour < 12) {
        return 'Good morning';
    }

    return hour < 18 ? 'Good afternoon' : 'Good evening';
}
