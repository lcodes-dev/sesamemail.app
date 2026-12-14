import { useForm } from '@inertiajs/react';

import { FormDrawer } from '@/components/ui/Drawer';
import Notice from '@/components/ui/Notice';
import RadioCards from '@/components/ui/RadioCards';
import { regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

export default function EnableRegion({
    account,
    available,
    enabled,
    onClose,
}: {
    account: string | null;
    available: string[];
    enabled: string[];
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useForm({ region: available[0] });
    const submit = () => form.post(`${base}/connection-regions`, { onSuccess: onClose, preserveScroll: true });

    return (
        <FormDrawer
            title="Enable a region"
            description={`Send from another AWS region${account ? ` in account ${account}` : ''}.`}
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Enable region"
            submitting={form.processing}
        >
            <div className="flex flex-col gap-1.5">
                <span className="text-ui font-semibold">Region</span>
                <RadioCards
                    name="region"
                    options={available.map((region) => ({
                        value: region,
                        title: regionName(region),
                        description: <span className="font-mono">{region}</span>,
                    }))}
                    value={form.data.region}
                    onChange={(region) => form.setData('region', region)}
                />
                {form.errors.region && <span className="text-xs text-bad">{form.errors.region}</span>}
                <span className="text-xs text-ink-muted">
                    Already enabled: <span className="font-mono">{enabled.join(', ')}</span>
                </span>
            </div>
            <Notice tone="warn">
                <b className="block">Starts in the SES sandbox</b>
                Up to 200 emails a day, to verified recipients only, until AWS grants production access. You can request
                it as soon as the region is on.
            </Notice>
        </FormDrawer>
    );
}
