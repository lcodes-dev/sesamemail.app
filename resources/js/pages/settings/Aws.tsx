import { Link, router } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import EnableRegion from '@/components/aws/EnableRegion';
import IngestCard, { type DroppedEvents } from '@/components/aws/IngestCard';
import RegionsPanel, { type SendingIdentity } from '@/components/aws/RegionsPanel';
import RequestProductionAccess from '@/components/aws/RequestProductionAccess';
import Button, { ButtonLink, buttonClass } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import Dialog from '@/components/ui/Dialog';
import KeyValueList, { type KeyValueItem } from '@/components/ui/KeyValueList';
import Notice, { UpdatePermissionsNotice } from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { connectionPills, credentialModes } from '@/lib/aws';
import { dateTime } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { Draft, ReadinessCheck } from '@/lib/productionAccess';
import type { AwsConnection, ConnectionRegion, RegionHealth, RegionProbe } from '@/types';

interface Props {
    draft: Draft;
    identities: SendingIdentity[];
    connection: AwsConnection | null;
    external_id: string | null;
    update_permissions_url: string | null;
    regions: ConnectionRegion[];
    available: string[];
    ingest: RegionHealth[];
    drops: DroppedEvents[] | null;
    readiness?: ReadinessCheck[] | null;
    region_probes?: RegionProbe[] | null;
}

export default function Aws({
    draft,
    identities,
    connection,
    external_id,
    update_permissions_url,
    regions,
    available,
    ingest,
    drops,
}: Props) {
    const { base } = useWorkspace();
    const query = useQuery();
    const [enabling, setEnabling] = useState(query.get('enable') !== null && available.length > 0);
    const [disconnecting, setDisconnecting] = useState(false);
    const [disconnectBusy, setDisconnectBusy] = useState(false);
    const [requesting, setRequesting] = useState(
        regions.find((region) => region.region === query.get('production') && region.status === 'sandbox')?.region ??
            null,
    );
    const declined = regions.find(
        (region) =>
            region.status === 'sandbox' &&
            (region.pa_review_status === 'denied' || region.pa_review_status === 'closed'),
    )?.region;
    // The checks look up DNS and load the website, so they're asked for only for the region being requested, or
    // the declined one whose open items the notice lists.
    const checking = requesting ?? declined ?? null;
    const [checked, setChecked] = useState<{ region: string; checks: ReadinessCheck[] } | null>(null);
    useEffect(() => {
        if (checking === null) {
            return;
        }
        router.reload({
            only: ['readiness'],
            data: { readiness: checking },
            onSuccess: (page) => {
                const checks = (page.props as unknown as Props).readiness;
                if (checks) {
                    setChecked({ region: checking, checks });
                }
            },
        });
    }, [checking]);

    if (!connection) {
        return (
            <AppLayout title="AWS connection">
                <Card
                    title="Connect your AWS account"
                    description="Sesame provisions SES in your own account: identities, DKIM, configuration sets and event delivery."
                    footer={<ButtonLink href={`${base}/aws-connections/create`}>Connect AWS</ButtonLink>}
                />
            </AppLayout>
        );
    }

    const retest = () => router.post(`${base}/aws-connections/${connection.id}/verifications`);
    const pill = connectionPills[connection.status];
    const accountItems: KeyValueItem[] = [
        { label: 'AWS account', value: connection.account_id ?? '—' },
        { label: 'Credentials', value: credentialModes[connection.credential_mode] },
        ...(connection.role_arn ? [{ label: 'Role ARN', value: connection.role_arn }] : []),
        ...(connection.access_key_id
            ? [
                  {
                      label: 'Access key',
                      value: (
                          <span className="flex items-center gap-3">
                              <span>
                                  …{connection.access_key_id.slice(-4)}
                                  {connection.credentials_saved_at &&
                                      ` · added ${dateTime(connection.credentials_saved_at)}`}
                              </span>
                              <Link
                                  href={`${base}/aws-connections/create`}
                                  className="font-sans font-semibold text-ink"
                              >
                                  Replace keys
                              </Link>
                          </span>
                      ),
                  },
              ]
            : []),
        ...(external_id ? [{ label: 'External ID', value: <CopyField value={external_id} /> }] : []),
    ];

    return (
        <AppLayout title="AWS connection">
            <PageHeader
                title="AWS connection"
                badge={<Pill status={pill.status}>{pill.label}</Pill>}
                description={
                    connection.last_verified_at
                        ? `Last verified ${dateTime(connection.last_verified_at)}`
                        : 'Not verified yet'
                }
                actions={
                    <>
                        <ButtonLink href={`${base}/aws-connections/create`} variant="secondary">
                            Change connection
                        </ButtonLink>
                        <Button onClick={retest}>Re-test connection</Button>
                    </>
                }
            />

            {update_permissions_url && (
                <UpdatePermissionsNotice url={update_permissions_url} className="mb-4">
                    Sesame needs a few more AWS permissions for newer features.
                </UpdatePermissionsNotice>
            )}

            {connection.last_error && (
                <Notice tone="bad" className="mb-4">
                    {connection.last_error}
                </Notice>
            )}

            <div className="flex flex-col gap-3">
                <RegionsPanel
                    regions={regions}
                    identities={identities}
                    canEnable={available.length > 0}
                    onEnable={() => setEnabling(true)}
                    onRequest={setRequesting}
                    domain={draft.domain}
                    readiness={checked}
                />

                <IngestCard title="Event ingest" regions={ingest} drops={drops} />

                <Card title="Account">
                    <KeyValueList items={accountItems} mono />
                    <p className="mt-3 mb-0 text-ui text-ink-muted">
                        SES charges for what you send appear on this AWS account’s own bill.
                    </p>
                </Card>

                <Card
                    title="IAM permissions"
                    description="The policy Sesame needs, and a CloudFormation template that creates a role with it."
                    footer={
                        <>
                            <a href="/aws/iam-policy.json" className={buttonClass('secondary')}>
                                Download IAM policy
                            </a>
                            {external_id && (
                                <a
                                    href={`/aws/cloudformation.yaml?external_id=${encodeURIComponent(external_id)}`}
                                    className={buttonClass('secondary')}
                                >
                                    Download CloudFormation template
                                </a>
                            )}
                        </>
                    }
                />
                <Card
                    title="Disconnect AWS account"
                    description="Unsubscribes Sesame’s SNS webhooks and removes this connection so you can connect a different AWS account. Deletes your Sesame-stored identities, inboxes, and inbox conversations; messages, templates, and contacts stay intact."
                    footer={
                        <Button variant="danger" onClick={() => setDisconnecting(true)}>
                            Disconnect AWS account
                        </Button>
                    }
                />
            </div>
            {disconnecting && (
                <Dialog
                    title="Disconnect this AWS account?"
                    lead="Sesame will unsubscribe its SNS webhooks, pause active or scheduled campaigns, and permanently delete this connection’s Sesame-side regions, identities, inboxes, and inbox conversations (they cannot be rebuilt from AWS). Your sent messages, templates, and contacts stay intact, and nothing is deleted inside your AWS account (delete the CloudFormation stack in AWS to also revoke the IAM role)."
                    onClose={() => !disconnectBusy && setDisconnecting(false)}
                    footer={
                        <>
                            <Button
                                variant="secondary"
                                disabled={disconnectBusy}
                                onClick={() => setDisconnecting(false)}
                            >
                                Cancel
                            </Button>
                            <Button
                                variant="danger"
                                disabled={disconnectBusy}
                                onClick={() =>
                                    router.delete(`${base}/aws-connections/${connection.id}`, {
                                        onStart: () => setDisconnectBusy(true),
                                        onFinish: () => setDisconnectBusy(false),
                                    })
                                }
                            >
                                {disconnectBusy ? 'Disconnecting…' : 'Disconnect'}
                            </Button>
                        </>
                    }
                />
            )}
            {requesting && (
                <RequestProductionAccess
                    region={requesting}
                    base={base}
                    draft={draft}
                    readiness={checked?.region === requesting ? checked.checks : undefined}
                    onClose={() => setRequesting(null)}
                />
            )}
            {enabling && (
                <EnableRegion
                    account={connection.account_id}
                    available={available}
                    enabled={regions.map((region) => region.region)}
                    onClose={() => setEnabling(false)}
                />
            )}
        </AppLayout>
    );
}
