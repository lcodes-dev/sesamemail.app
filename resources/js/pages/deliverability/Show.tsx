import { useRef, useState } from 'react';

import Advanced, { type PostmasterStatus, type RegionSettings } from '@/components/deliverability/Advanced';
import DmarcReports, { type DmarcDomain } from '@/components/deliverability/DmarcReports';
import Monitoring, { type DeliveryStats, type Look } from '@/components/deliverability/Monitoring';
import Domains, { type DomainReadiness, type WarmUpSender } from '@/components/deliverability/Domains';
import { UpdatePermissionsNotice } from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import AppLayout from '@/layouts/AppLayout';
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

export default function Show(props: Props) {
    const [advanced, setAdvanced] = useState(false);
    const [reports, setReports] = useState(false);
    const settings = useRef<HTMLDivElement>(null);
    const showReports = () => {
        setAdvanced(true);
        setReports(true);
        requestAnimationFrame(() => settings.current?.scrollIntoView({ behavior: 'smooth' }));
    };

    return (
        <AppLayout title="Deliverability">
            <PageHeader title="Deliverability" description="Whether inboxes trust your email." />
            <div className="flex flex-col gap-3">
                <Domains
                    senders={props.warmups}
                    readiness={props.readiness}
                    paces={props.paces}
                    onReports={showReports}
                />
                <Monitoring look={props.look} days={props.days} providers={props.providers} senders={props.warmups} />
                <div ref={settings} className="flex flex-col gap-3">
                    {props.update_permissions_url && advanced && (
                        <UpdatePermissionsNotice url={props.update_permissions_url}>
                            Sesame needs a few more permissions in AWS to change the settings below.
                        </UpdatePermissionsNotice>
                    )}
                    <Advanced
                        regions={props.regions}
                        canManage={props.can_manage_aws && !props.permissions_outdated}
                        postmaster={props.postmaster}
                        postmasterEnabled={props.postmaster_enabled}
                        open={advanced}
                        onToggle={setAdvanced}
                    >
                        <DmarcReports domains={props.dmarc} open={reports} onToggle={setReports} />
                    </Advanced>
                </div>
            </div>
        </AppLayout>
    );
}
