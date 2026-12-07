import { usePage, usePoll } from '@inertiajs/react';
import { useEffect } from 'react';

export function useWorkspace() {
    const { workspace } = usePage().props;

    if (!workspace) {
        throw new Error('This page needs a current workspace');
    }

    return { ...workspace, base: `/w/${workspace.slug}` };
}

export function useQuery() {
    return new URLSearchParams(usePage().url.split('?')[1]);
}

export function usePollWhile(active: boolean, interval: number, only: string[]) {
    const { start, stop } = usePoll(interval, { only }, { autoStart: false });

    useEffect(() => {
        if (active) {
            start();
        } else {
            stop();
        }
    }, [active, start, stop]);
}
