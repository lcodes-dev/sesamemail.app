import { Link, usePage } from '@inertiajs/react';

import Shell, { type Crumb, type NavGroup, initials } from '@/components/Shell';
import type { SharedWorkspace } from '@/types';

interface Props {
    title: string;
    parent?: Crumb;
    children: React.ReactNode;
}

export default function AppLayout({ title, parent, children }: Props) {
    const { user, workspace, workspaces } = usePage().props;

    if (!workspace) {
        throw new Error('AppLayout needs a current workspace');
    }

    return (
        <Shell
            title={title}
            parent={parent}
            nav={workspaceNav(workspace)}
            card={{ initials: initials(workspace.name), name: workspace.name, context: workspace.slug }}
            switcher={workspaces
                .filter((other) => other.slug !== workspace.slug)
                .map((other) => ({ label: other.name, href: `/w/${other.slug}` }))}
            chip={`${workspace.mode === 'byo' ? 'byo' : 'tenant'} · ${workspace.home_region}`}
            footer={
                user?.platform_role && (
                    <Link href="/admin" className="px-2.5 text-xs">
                        Platform admin →
                    </Link>
                )
            }
        >
            {children}
        </Shell>
    );
}

function workspaceNav(workspace: SharedWorkspace): NavGroup[] {
    const base = `/w/${workspace.slug}`;

    return [
        { group: 'Overview', items: [{ label: 'Dashboard', href: base }] },
        {
            group: 'Sending',
            items: [
                { label: 'Domains & senders', href: `${base}/identities` },
                ...(workspace.mode === 'byo' ? [{ label: 'Regions & access', href: `${base}/regions` }] : []),
            ],
        },
        ...(workspace.mode === 'byo' && ['owner', 'admin'].includes(workspace.role)
            ? [{ group: 'Settings', items: [{ label: 'AWS connection', href: `${base}/settings/aws` }] }]
            : []),
    ];
}
