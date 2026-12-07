import type { WorkspaceRole } from '@/types';

export const roleNames: Record<WorkspaceRole, string> = {
    owner: 'Owner',
    admin: 'Admin',
    developer: 'Developer',
    campaign_manager: 'Campaign manager',
    viewer: 'Support',
};

export const invitableRoles = [
    {
        value: 'admin',
        title: 'Admin',
        description: 'Everything but billing: the AWS connection, regions and who’s on the team.',
    },
    {
        value: 'developer',
        title: 'Developer',
        description: 'Senders, templates, API keys, webhooks and events. Can’t change the AWS connection or the team.',
    },
    {
        value: 'campaign_manager',
        title: 'Campaign manager',
        description: 'Campaigns, audience lists and templates. Can send, but not touch senders or keys.',
    },
] as const;

export type InvitableRole = (typeof invitableRoles)[number]['value'];
