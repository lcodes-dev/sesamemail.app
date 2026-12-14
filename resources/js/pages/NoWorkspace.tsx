import { Link, usePage } from '@inertiajs/react';

import { ButtonLink, buttonClass } from '@/components/ui/Button';
import AuthLayout from '@/layouts/AuthLayout';

export default function NoWorkspace() {
    const { user, saas_enabled } = usePage().props;

    return (
        <AuthLayout
            title="You're not in a workspace"
            lead={
                saas_enabled
                    ? `${user?.email} isn't a member of any workspace yet. Create one, or ask a workspace owner to invite you and open the link in the invitation email.`
                    : `${user?.email} isn't a member of any workspace yet. Ask a workspace owner to invite you, then open the link in the invitation email.`
            }
        >
            <div className="flex flex-col gap-2">
                {saas_enabled && (
                    <ButtonLink href="/workspaces/create" className="w-full">
                        Create a workspace
                    </ButtonLink>
                )}
                <Link href="/logout" method="delete" as="button" className={`${buttonClass('secondary')} w-full`}>
                    Log out
                </Link>
            </div>
        </AuthLayout>
    );
}
