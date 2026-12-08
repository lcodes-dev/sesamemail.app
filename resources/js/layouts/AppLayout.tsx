import { usePage } from '@inertiajs/react';

import Shell, { type Crumb, type NavItem, initials } from '@/components/Shell';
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

    const base = `/w/${workspace.slug}`;

    return (
        <Shell
            title={title}
            parent={parent}
            nav={workspaceNav(workspace, base)}
            card={{
                initials: initials(workspace.name),
                name: workspace.name,
                context: `Own AWS · ${workspace.home_region}`,
            }}
            switcher={[
                ...workspaces
                    .filter((other) => other.slug !== workspace.slug)
                    .map((other) => ({ label: other.name, href: `/w/${other.slug}` })),
                ...(user?.platform_role ? [{ label: 'Platform admin', href: '/admin' }] : []),
            ]}
            actions={[
                { label: 'Add a sender', href: `${base}/identities?add=1` },
                { label: 'Create an API key', href: `${base}/developers?create=1` },
            ]}
        >
            {children}
        </Shell>
    );
}

function workspaceNav(workspace: SharedWorkspace, base: string): NavItem[] {
    const noMarketing = workspace.locked.includes('marketing');

    return [
        { label: 'Overview', href: base, section: 'overview' },
        { label: 'Senders', href: `${base}/identities`, section: 'senders', badge: workspace.unverified_senders },
        { label: 'Templates', href: `${base}/templates`, section: 'templates' },
        { label: 'Campaigns', href: `${base}/campaigns`, section: 'campaigns', locked: noMarketing },
        {
            label: 'Audience',
            href: `${base}/contact-lists`,
            section: 'audience',
            also: [`${base}/suppressions`],
            locked: noMarketing,
        },
        { label: 'Events', href: `${base}/events`, section: 'events' },
        {
            label: 'Developers',
            href: `${base}/developers`,
            section: 'developers',
            badge: workspace.failing_webhooks,
            urgent: true,
            also: [`${base}/webhooks`],
        },
        {
            label: 'Settings',
            href: `${base}/settings`,
            section: 'settings',
            also: [`${base}/aws-connections`],
        },
    ];
}
