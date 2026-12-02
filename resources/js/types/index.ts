export type WorkspaceMode = 'byo' | 'tenant';

export type WorkspaceRole = 'owner' | 'admin' | 'developer' | 'campaign_manager' | 'viewer';

export interface SharedUser {
    id: string;
    name: string;
    email: string;
    platform_role: 'owner' | 'support' | null;
}

export interface SharedWorkspace {
    slug: string;
    name: string;
    mode: WorkspaceMode;
    home_region: string;
    role: WorkspaceRole;
}

export interface SharedProps {
    [key: string]: unknown;
    user: SharedUser | null;
    workspace: SharedWorkspace | null;
    workspaces: { slug: string; name: string }[];
    saas_enabled: boolean;
}
