import type { WorkspaceRole } from '@/types';

export const roleNames: Record<WorkspaceRole, string> = {
    owner: 'Owner',
    member: 'Member',
};

export const invitableRoles = [
    {
        value: 'owner',
        title: 'Owner',
        description: 'Full access, including the AWS connection, billing and who’s on the team.',
    },
    {
        value: 'member',
        title: 'Member',
        description:
            'Senders, inboxes, templates, campaigns, audience, API keys and events. Can’t manage the team, billing or the AWS connection.',
    },
] as const;

export type InvitableRole = (typeof invitableRoles)[number]['value'];
