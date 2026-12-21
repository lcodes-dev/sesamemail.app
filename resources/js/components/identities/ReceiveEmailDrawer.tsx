import { Link, router, usePage } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Drawer from '@/components/ui/Drawer';
import Notice from '@/components/ui/Notice';
import ReceivingRecords from '@/components/inboxes/ReceivingRecords';
import Step from '@/components/ui/Step';
import { useWorkspace } from '@/lib/hooks';
import type { Identity, ReceivingDomain } from '@/types';

export default function ReceiveEmailDrawer({
    domain,
    receiving,
    onClose,
}: {
    domain: Identity;
    receiving: ReceivingDomain;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const { errors } = usePage().props;
    const ready = receiving.status === 'verified';
    const stop = () =>
        router.delete(`${base}/identities/${domain.id}/receiving`, { preserveScroll: true, onSuccess: onClose });
    const check = () =>
        router.post(`${base}/identities/${receiving.id}/dns-checks`, {}, { preserveScroll: true, preserveState: true });

    return (
        <Drawer
            title={`Receive email for ${domain.name}`}
            onClose={onClose}
            footer={
                <>
                    <Button variant="danger" onClick={stop} className="mr-auto">
                        {ready ? 'Stop receiving' : 'Cancel'}
                    </Button>
                    <Button variant="secondary" onClick={check}>
                        Check now
                    </Button>
                    <Button onClick={onClose}>Done</Button>
                </>
            }
        >
            <p className="m-0">
                Sesame receives at <b>{receiving.name}</b>, a sub-domain only Sesame uses. Your normal email on{' '}
                {domain.name} keeps working.
            </p>

            <ol className="m-0 flex list-none flex-col gap-3.5 p-0">
                <Step number={1} tone="solid" title="Add these records where you manage your domain">
                    <p className="mt-0.5 mb-2.5 text-ui text-ink-muted">
                        Copy each one exactly. They only touch {receiving.name}.
                    </p>
                    <ReceivingRecords records={receiving.records} />
                </Step>
                <Step number={2} tone="solid" title="We check automatically">
                    <p className="mt-0.5 mb-0 text-ui text-ink-muted">
                        Usually a few minutes, sometimes up to a day. You can close this; we’ll show it on this page.
                    </p>
                </Step>
            </ol>

            {errors.identity && <p className="m-0 text-ui text-bad">{errors.identity}</p>}

            <Notice tone="neutral">
                Sesame adds one receiving rule in your AWS account. Your other rules stay as they are.
            </Notice>
            <p className="m-0 text-ui">
                After that,{' '}
                <Link href={`${base}/inboxes?add=1`} className="font-semibold text-ink">
                    create an inbox
                </Link>{' '}
                to pick which addresses land where.
            </p>
        </Drawer>
    );
}
