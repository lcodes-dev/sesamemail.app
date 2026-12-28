import { router } from '@inertiajs/react';

import Advanced, { type PostmasterStatus, type RegionSettings } from '@/components/deliverability/Advanced';
import DmarcReports, { type DmarcDomain } from '@/components/deliverability/DmarcReports';
import Monitoring, { type DeliveryStats, type Look } from '@/components/deliverability/Monitoring';
import Readiness, { type DomainReadiness } from '@/components/deliverability/Readiness';
import WarmUp, { type WarmUpSender } from '@/components/deliverability/WarmUp';
import { UpdatePermissionsNotice } from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Tabs from '@/components/ui/Tabs';
import AppLayout from '@/layouts/AppLayout';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { Paces } from '@/types';

interface Props {
    look: Look;
    paces: Paces;
    can_manage_aws: boolean;
    permissions_outdated: boolean;
    update_permissions_url: string | null;
    warmups: WarmUpSender[];
    readiness?: DomainReadiness[];
    providers?: DeliveryStats[];
    days?: DeliveryStats[];
    regions: RegionSettings[];
    dmarc?: DmarcDomain[];
    postmaster_enabled: boolean;
    postmaster: PostmasterStatus | null;
}

const everyTab = { readiness: 'Readiness', 'warm-up': 'Warm-up', monitoring: 'Monitoring' };

export default function Show(props: Props) {
    const { base, locked } = useWorkspace();
    const tabs: Partial<typeof everyTab> = locked.includes('marketing')
        ? { readiness: everyTab.readiness, monitoring: everyTab.monitoring }
        : everyTab;
    const asked = useQuery().get('tab') ?? '';
    const tab = (asked in tabs ? asked : 'readiness') as keyof typeof everyTab;

    return (
        <AppLayout title="Deliverability">
            <PageHeader
                title="Deliverability"
                description="Whether your mail reaches the inbox, and what to do when it doesn’t."
            />
            <div className="mb-3 flex">
                <Tabs
                    options={tabs}
                    value={tab}
                    onChange={(tab) =>
                        router.get(
                            `${base}/deliverability`,
                            { tab },
                            { preserveState: true, only: ['look'], replace: true },
                        )
                    }
                />
            </div>
            {tab === 'readiness' && <Readiness domains={props.readiness} />}
            {tab === 'warm-up' && <WarmUp senders={props.warmups} paces={props.paces} readiness={props.readiness} />}
            {tab === 'monitoring' && (
                <div className="flex flex-col gap-3">
                    <Monitoring look={props.look} days={props.days} providers={props.providers} />
                    {props.update_permissions_url && (
                        <UpdatePermissionsNotice url={props.update_permissions_url}>
                            Sesame needs a few more permissions in AWS to change the settings below.
                        </UpdatePermissionsNotice>
                    )}
                    <Advanced
                        regions={props.regions}
                        canManage={props.can_manage_aws && !props.permissions_outdated}
                        postmaster={props.postmaster}
                        postmasterEnabled={props.postmaster_enabled}
                    >
                        <DmarcReports domains={props.dmarc} />
                    </Advanced>
                </div>
            )}
        </AppLayout>
    );
}
