import type { SharedProps } from '@/types';

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: SharedProps;
        flashDataType: {
            toast?: string;
            api_key?: string;
            access_token?: string;
            signing_secret?: string;
            share_url?: string;
        };
    }
}
