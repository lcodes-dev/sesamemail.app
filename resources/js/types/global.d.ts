import type { SharedProps } from '@/types';

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: SharedProps;
        flashDataType: {
            toast?: string;
            /** What was just made without leaving the page. */
            list_id?: string;
            email_version_id?: string;
            image_url?: string;
            api_key?: string;
            webhook_secret?: string;
            share_url?: string;
            signed_up?: string;
            dns_setup_url?: string;
            invite_url?: string;
            newsletter?: { email: string; confirm: boolean };
        };
    }
}
