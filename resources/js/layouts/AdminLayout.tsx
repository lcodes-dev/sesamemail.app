import { Link, usePage } from '@inertiajs/react';

import Shell, { type Crumb, type NavGroup } from '@/components/Shell';

interface Props {
    title: string;
    parent?: Crumb;
    children: React.ReactNode;
}

const nav: NavGroup[] = [{ group: 'Platform', items: [{ label: 'Overview', href: '/admin' }] }];

export default function AdminLayout({ title, parent, children }: Props) {
    const { workspaces } = usePage().props;

    return (
        <Shell
            title={title}
            parent={parent}
            nav={nav}
            card={{ initials: 'P', name: 'Platform', context: 'admin console' }}
            chip="platform"
            footer={
                workspaces[0] && (
                    <Link href={`/w/${workspaces[0].slug}`} className="px-2.5 text-xs">
                        ← Back to workspace
                    </Link>
                )
            }
        >
            {children}
        </Shell>
    );
}
