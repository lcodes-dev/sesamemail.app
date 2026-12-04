import { usePage } from '@inertiajs/react';

import Shell, { type Crumb, type NavGroup } from '@/components/Shell';

interface Props {
    title: string;
    parent?: Crumb;
    children: React.ReactNode;
}

const nav: NavGroup[] = [
    {
        group: 'Platform',
        items: [
            { label: 'Overview', href: '/admin', section: 'overview' },
            { label: 'Tenants', href: '/admin/tenants', section: 'senders' },
            { label: 'Limit requests', href: '/admin/limit-requests', section: 'regions' },
            { label: 'Shared AWS', href: '/admin/platform-connection', section: 'settings' },
            { label: 'Event ingest', href: '/admin/ingest', section: 'events' },
        ],
    },
];

export default function AdminLayout({ title, parent, children }: Props) {
    const { workspaces } = usePage().props;

    return (
        <Shell
            title={title}
            parent={parent}
            nav={nav}
            card={{ initials: 'P', name: 'Platform', context: 'Admin console' }}
            switcher={workspaces.map((workspace) => ({ label: workspace.name, href: `/w/${workspace.slug}` }))}
        >
            {children}
        </Shell>
    );
}
