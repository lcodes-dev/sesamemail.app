import { usePage, usePoll } from '@inertiajs/react';
import { useEffect } from 'react';

import { useToast } from '@/components/ui/Toast';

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

export function useCopy(message = 'Copied to clipboard') {
    const toast = useToast();

    return (text: string, label = message) => {
        void navigator.clipboard.writeText(text).then(
            () => toast(label),
            () => toast('Could not copy to clipboard'),
        );
    };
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
