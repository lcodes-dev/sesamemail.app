export interface RegionHealth {
    id: string;
    account: string | null;
    account_id: string | null;
    readable: boolean;
    region: string;
    wiring_status: 'pending' | 'ready' | 'failed';
    last_event_at: string | null;
}
