import { router, useForm } from '@inertiajs/react';
import { useEffect, useEffectEvent, useRef, useState } from 'react';

import Button from '@/components/ui/Button';
import { FormDrawer } from '@/components/ui/Drawer';
import Icon from '@/components/ui/Icon';
import Notice from '@/components/ui/Notice';
import Pill from '@/components/ui/Pill';
import RadioCards from '@/components/ui/RadioCards';
import { number, plural, regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { RegionProbe } from '@/types';

interface Props {
    region_probes?: RegionProbe[] | null;
}

function probeDescription(probe: RegionProbe) {
    if (!probe.available) {
        return probe.error ?? 'Opt-in region not enabled in AWS';
    }
    const parts: string[] = [];
    if (probe.identities_count > 0) {
        parts.push(
            `${plural(probe.identities_count, 'identity', 'identities')} in SES (${number(probe.verified_count)} verified)`,
        );
    }
    parts.push(
        probe.production_access
            ? `${number(probe.max_24h)}/day`
            : `${number(probe.max_24h)}/day · verified recipients only`,
    );

    return parts.join(' · ');
}

function ProbePill({ probe }: { probe: RegionProbe }) {
    if (!probe.available) {
        return <Pill tone="neutral">Unavailable</Pill>;
    }
    if (probe.production_access) {
        return <Pill tone="ok">Production</Pill>;
    }

    return <Pill tone="warn">Sandbox</Pill>;
}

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
    const [probes, setProbes] = useState<RegionProbe[] | null>(null);
    const [loading, setLoading] = useState(true);
    const picked = useRef(false);
    const form = useForm({ region: available[0] ?? '' });

    const load = (refresh: boolean) => {
        setLoading(true);
        router.reload({
            only: ['region_probes'],
            data: refresh ? { probe_refresh: '1' } : {},
            onSuccess: (page) => {
                const loaded = (page.props as unknown as Props).region_probes ?? [];
                setProbes(loaded);
                if (!picked.current) {
                    const first = loaded.find((probe) => probe.available);
                    if (first) {
                        form.setData('region', first.region);
                    }
                }
            },
            onFinish: () => setLoading(false),
        });
    };
    const loadOnOpen = useEffectEvent(() => load(false));
    useEffect(() => {
        loadOnOpen();
    }, []);

    const selected = probes?.find((probe) => probe.region === form.data.region) ?? null;
    const submit = () => form.post(`${base}/connection-regions`, { onSuccess: onClose, preserveScroll: true });

    return (
        <FormDrawer
            title="Enable a region"
            description={`Send from another AWS region${account ? ` in account ${account}` : ''}.`}
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Enable region"
            submitting={form.processing}
            disabled={loading || !selected?.available}
        >
            <div className="flex flex-col gap-1.5">
                <div className="flex items-center justify-between gap-2">
                    <span className="text-ui font-semibold">Region</span>
                    <Button variant="secondary" size="sm" onClick={() => load(true)} disabled={loading}>
                        <Icon name="refresh" className={`size-3.5 ${loading ? 'animate-spin' : ''}`} />
                        Refresh
                    </Button>
                </div>
                {probes === null && loading ? (
                    <p
                        className="m-0 rounded-control border border-line bg-surface px-3 py-3 text-ui text-ink-muted"
                        role="status"
                    >
                        Checking your AWS account across regions…
                    </p>
                ) : probes && probes.length > 0 ? (
                    <RadioCards
                        name="region"
                        options={probes.map((probe) => ({
                            value: probe.region,
                            title: (
                                <span className="flex flex-wrap items-baseline gap-1.5">
                                    {regionName(probe.region)}
                                    <span className="font-mono text-xs font-normal text-ink-muted">{probe.region}</span>
                                </span>
                            ),
                            description: probeDescription(probe),
                            trailing: <ProbePill probe={probe} />,
                            disabled: !probe.available,
                        }))}
                        value={form.data.region}
                        onChange={(region) => {
                            picked.current = true;
                            form.setData('region', region);
                        }}
                    />
                ) : (
                    <p className="m-0 text-ui text-ink-muted">
                        Couldn’t check your regions right now. Press Refresh to try again.
                    </p>
                )}
                {form.errors.region && <span className="text-xs text-bad">{form.errors.region}</span>}
                <span className="text-xs text-ink-muted">
                    Already enabled: <span className="font-mono">{enabled.join(', ')}</span>
                </span>
            </div>
            {selected?.available &&
                (selected.production_access ? (
                    <Notice tone="ok" icon="shield">
                        <b className="block">Already in production</b>
                        This region can send up to {number(selected.max_24h)} emails a day.
                        {selected.identities_count > 0 &&
                            ` Its ${plural(selected.identities_count, 'identity', 'identities')} in SES can be imported right after enabling.`}
                    </Notice>
                ) : (
                    <Notice tone="warn">
                        <b className="block">Starts in the SES sandbox</b>
                        Up to {number(selected.max_24h)} emails a day, to verified recipients only, until AWS grants
                        production access. You can request it as soon as the region is on.
                        {selected.identities_count > 0 &&
                            ` Its ${plural(selected.identities_count, 'identity', 'identities')} in SES can be imported right after enabling.`}
                    </Notice>
                ))}
        </FormDrawer>
    );
}
