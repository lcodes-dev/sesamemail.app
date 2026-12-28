import type { SharedProps } from '@/types';

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: SharedProps;
        flashDataType: {
            toast?: string;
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
