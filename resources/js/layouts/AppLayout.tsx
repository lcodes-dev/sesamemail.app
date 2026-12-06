import { router, usePage } from '@inertiajs/react';

import Button from '@/components/Button';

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
                context: `${workspace.mode === 'byo' ? 'Own AWS' : 'Shared AWS'} · ${workspace.home_region}`,
            }}
            switcher={[
                ...workspaces
                    .filter((other) => other.slug !== workspace.slug)
                    .map((other) => ({ label: other.name, href: `/w/${other.slug}` })),
                ...(user?.platform_role ? [{ label: 'Platform admin', href: '/admin' }] : []),
            ]}
            actions={[
                { label: 'Add a domain', href: `${base}/identities?add=domain` },
                { label: 'Add a single email address', href: `${base}/identities?add=email` },
                { label: 'Create an API key', href: `${base}/developers?create=1` },
            ]}
        >
            {workspace.impersonating && (
                <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-lg bg-warn-bg px-3.5 py-3 text-[13px] text-warn">
                    <span>
                        You opened {workspace.name} from the admin area, as {workspace.role}. Everything you change is
                        logged.
                    </span>
                    <Button variant="secondary" onClick={() => router.delete('/admin/impersonation')}>
                        Leave
                    </Button>
                </div>
            )}
            {children}
        </Shell>
    );
}

function workspaceNav(workspace: SharedWorkspace, base: string): NavItem[] {
    const byo = workspace.mode === 'byo';
    const settings = byo ? `${base}/settings/aws` : `${base}/sending-limits`;
    const canSeeSettings = !byo || ['owner', 'admin'].includes(workspace.role);

    return [
        { label: 'Overview', href: base, section: 'overview' },
        { label: 'Senders', href: `${base}/identities`, section: 'senders', badge: workspace.unverified_senders },
        { label: 'Templates', href: `${base}/templates`, section: 'templates' },
        { label: 'Campaigns', href: `${base}/campaigns`, section: 'campaigns' },
        { label: 'Audience', href: `${base}/contact-lists`, section: 'audience', also: [`${base}/suppressions`] },
        { label: 'Events', href: `${base}/events`, section: 'events' },
        {
            label: 'Developers',
            href: `${base}/developers`,
            section: 'developers',
            badge: workspace.failing_webhooks,
            urgent: true,
            also: [`${base}/webhooks`, `${base}/access-tokens`, `${base}/ai-connections`],
        },
        ...(canSeeSettings
            ? [{ label: 'Settings', href: settings, section: 'settings' as const, also: [`${base}/aws-connections`] }]
            : []),
    ];
}
