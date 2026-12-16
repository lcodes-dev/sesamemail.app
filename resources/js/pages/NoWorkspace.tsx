import { Link, usePage } from '@inertiajs/react';

import { buttonClass } from '@/components/ui/Button';
import AuthLayout from '@/layouts/AuthLayout';

export default function NoWorkspace() {
    const { user } = usePage().props;

    return (
        <AuthLayout
            title="You're not in a workspace"
            lead={`${user?.email} isn't a member of any workspace yet. Ask a workspace owner to invite you, then open the link in the invitation email.`}
        >
            <div className="flex flex-col gap-2">
                <Link href="/logout" method="delete" as="button" className={`${buttonClass('secondary')} w-full`}>
                    Log out
                </Link>
            </div>
        </AuthLayout>
    );
}
