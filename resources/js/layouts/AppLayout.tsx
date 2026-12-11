import { router, usePage } from '@inertiajs/react';

import Shell, { type Crumb, type NavItem, initials } from '@/components/Shell';
import type { SharedWorkspace } from '@/types';

interface Props {
    title: string;
    parent?: Crumb;
    bleed?: boolean;
    children: React.ReactNode;
}

export default function AppLayout({ title, parent, bleed, children }: Props) {
    const { user, workspace, workspaces } = usePage().props;

    if (!workspace) {
        throw new Error('AppLayout needs a current workspace');
    }

    const base = `/w/${workspace.slug}`;

    return (
        <Shell
            title={title}
            parent={parent}
            bleed={bleed}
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
            workspace={{ base, name: workspace.name, me: user?.id ?? '' }}
            actions={[
                {
                    label: 'Add an address or domain',
                    hint: 'Add…',
                    icon: 'plus',
                    tone: 'bg-(--section-senders)',
                    run: () => router.visit(`${base}/identities?add=address`),
                },
                {
                    label: 'Create an inbox',
                    detail: 'Shared or Support',
                    hint: 'Create…',
                    icon: 'inbox',
                    tone: 'bg-(--section-inbox)',
                    run: () => router.visit(`${base}/inboxes?add=1`),
                },
                {
                    label: 'New campaign',
                    hint: 'Open',
                    icon: 'campaigns',
                    tone: 'bg-(--section-campaigns)',
                    run: () => router.visit(`${base}/campaigns?new=1`),
                },
                {
                    label: 'Send a test email',
                    detail: 'From an address you pick',
                    hint: 'Send…',
                    icon: 'send',
                    tone: 'bg-(--section-senders)',
                    run: () => router.visit(`${base}/identities`),
                },
                {
                    label: 'Create an API key',
                    hint: 'Create',
                    icon: 'key',
                    tone: 'bg-(--section-developers)',
                    run: () => router.visit(`${base}/developers?create=1`),
                },
                {
                    label: 'New template',
                    hint: 'Create',
                    icon: 'templates',
                    tone: 'bg-(--section-templates)',
                    run: () => router.visit(`${base}/templates?new=1`),
                },
                {
                    label: 'Read the API docs',
                    hint: 'Open',
                    icon: 'developers',
                    tone: 'bg-(--section-developers)',
                    run: () => router.visit('/docs/api'),
                },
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
        {
            label: 'Addresses',
            href: `${base}/identities`,
            section: 'senders',
            group: 'Email',
            badge: workspace.unverified_senders,
        },
        {
            label: 'Inbox',
            href: `${base}/inboxes`,
            section: 'inbox',
            group: 'Email',
            badge: workspace.unread_conversations,
            urgent: true,
            locked: workspace.locked.includes('mailboxes'),
        },
        { label: 'Templates', href: `${base}/templates`, section: 'templates', group: 'Email' },
        { label: 'Events', href: `${base}/events`, section: 'events', group: 'Email' },
        {
            label: 'Campaigns',
            href: `${base}/campaigns`,
            section: 'campaigns',
            group: 'Marketing',
            locked: noMarketing,
        },
        {
            label: 'Audience',
            href: `${base}/contact-lists`,
            section: 'audience',
            group: 'Marketing',
            also: [`${base}/suppressions`],
            locked: noMarketing,
        },
        {
            label: 'Developers',
            href: `${base}/developers`,
            section: 'developers',
            group: 'Workspace',
            badge: workspace.failing_webhooks,
            urgent: true,
            also: [`${base}/webhooks`],
        },
        {
            label: 'Settings',
            href: `${base}/settings`,
            section: 'settings',
            group: 'Workspace',
            also: [`${base}/aws-connections`],
        },
    ];
}
