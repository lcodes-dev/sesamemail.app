export interface RegionHealth {
    id: string;
    account: string | null;
    account_id: string | null;
    readable: boolean;
    region: string;
    wiring_status: 'pending' | 'ready' | 'failed';
    last_event_at: string | null;
    waiting: number | null;
    dead_letters: number | null;
}

export function backingUp(region: RegionHealth) {
    return (region.waiting ?? 0) > 100;
}
