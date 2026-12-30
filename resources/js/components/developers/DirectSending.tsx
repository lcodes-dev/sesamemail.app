import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import Dialog from '@/components/ui/Dialog';
import Drawer, { FormDrawer } from '@/components/ui/Drawer';
import Field, { SelectField } from '@/components/ui/Field';
import KeyValueList from '@/components/ui/KeyValueList';
import Notice, { UpdatePermissionsNotice } from '@/components/ui/Notice';
import { RowAction } from '@/components/ui/primitives';
import Tabs from '@/components/ui/Tabs';
import { ago, regionName } from '@/lib/format';
import { useCopy, useWorkspace } from '@/lib/hooks';
import type { CreatedSendCredential, SendCredential } from '@/types';

interface Region {
    region: string;
    smtp_host: string;
    configuration_set: string | null;
}

interface Props {
    regions: Region[];
    url: string;
    credentials: SendCredential[];
    canManageAws: boolean;
    permissionsOutdated: boolean;
    updatePermissionsUrl: string | null;
}

export default function DirectSending({
    regions,
    url,
    credentials,
    canManageAws,
    permissionsOutdated,
    updatePermissionsUrl,
}: Props) {
    const { base } = useWorkspace();
    const created = usePage().flash.send_credential;
    const [creating, setCreating] = useState(false);
    const [revoking, setRevoking] = useState<SendCredential | null>(null);
    const [revealed, setRevealed] = useState<string | null>(null);
    const configurationSet = regions[0]?.configuration_set;

    return (
        <>
            <Card
                title="Other ways to send"
                description={
                    <>
                        Over SMTP (port 587, STARTTLS) or the AWS SDK
                        {configurationSet && (
                            <>
                                , with configuration set <code className="font-mono">{configurationSet}</code>
                            </>
                        )}{' '}
                        so events still reach Sesame. <Link href="/docs/api#direct-sending">More in the API docs</Link>
                    </>
                }
                flush
            >
                {regions.length > 0 && (
                    <div>
                        {regions.map((region) => (
                            <div key={region.region} className="border-t border-line px-3.5 py-3 first:border-t-0">
                                <KeyValueList
                                    labelWidth="140px"
                                    items={[
                                        { label: 'Region', value: <CopyField value={region.region} /> },
                                        { label: 'SMTP host', value: <CopyField value={region.smtp_host} /> },
                                        ...(region.configuration_set
                                            ? [
                                                  {
                                                      label: 'Configuration set',
                                                      value: <CopyField value={region.configuration_set} />,
                                                  },
                                              ]
                                            : []),
                                    ]}
                                />
                            </div>
                        ))}
                    </div>
                )}
                {(regions.length > 0 || credentials.length > 0) && (
                    <div className="border-t border-line px-3.5 py-3">
                        <div className="mb-2.5 flex flex-wrap items-start justify-between gap-2">
                            <div>
                                <h3 className="m-0 text-ui font-semibold">SES send-only keys</h3>
                                <p className="mt-0.5 mb-0 text-ui text-ink-muted">
                                    Scoped IAM credentials for sending through SES with the AWS SDK or SMTP. Shown once.
                                </p>
                            </div>
                            {canManageAws && regions.length > 0 && !permissionsOutdated && (
                                <Button variant="secondary" size="sm" onClick={() => setCreating(true)}>
                                    Create SES key
                                </Button>
                            )}
                        </div>
                        {permissionsOutdated &&
                            (updatePermissionsUrl ? (
                                <UpdatePermissionsNotice url={updatePermissionsUrl} className="mb-2.5">
                                    Update the stack to create send-only SES keys from Sesame.
                                </UpdatePermissionsNotice>
                            ) : canManageAws ? (
                                <Notice tone="warn" className="mb-2.5">
                                    Sesame needs updated AWS permissions to create send-only SES keys. Download the
                                    updated template or policy in{' '}
                                    <Link href={`${base}/settings/aws`}>AWS settings</Link>.
                                </Notice>
                            ) : (
                                <p className="mt-0 mb-2.5 text-ui text-ink-muted">
                                    A workspace owner needs to update AWS permissions before send-only SES keys can be
                                    created.
                                </p>
                            ))}
                        {credentials.length > 0 ? (
                            <table className="data-table rounded-control border border-line">
                                <thead>
                                    <tr>
                                        <th>Name</th>
                                        <th>Access key</th>
                                        <th>Created</th>
                                        <th />
                                    </tr>
                                </thead>
                                <tbody>
                                    {credentials.map((credential) => (
                                        <tr key={credential.id}>
                                            <td>
                                                <span className="font-semibold">{credential.name}</span>
                                                <span className="block font-mono text-xs text-ink-muted">
                                                    {credential.region}
                                                </span>
                                            </td>
                                            <td>
                                                <code className="font-mono text-ui">{credential.access_key_id}</code>
                                            </td>
                                            <td className="text-ink-muted">{ago(credential.created_at)}</td>
                                            <td className="w-0 text-right">
                                                {canManageAws && (
                                                    <RowAction label="Revoke" onClick={() => setRevoking(credential)} />
                                                )}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        ) : (
                            <p className="m-0 text-ui text-ink-muted">No SES keys yet.</p>
                        )}
                    </div>
                )}
                <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-line px-3.5 py-2.5 text-ui">
                    <b className="font-semibold">Mailgun-compatible</b>
                    <div className="min-w-0 flex-1">
                        <CopyField value={url} />
                    </div>
                    <Link href="/docs/api#mailgun">Docs</Link>
                </div>
                <p className="m-0 border-t border-line px-3.5 py-2.5 text-ui text-ink-muted">
                    {regions.length === 0
                        ? 'No region has finished setting up yet.'
                        : 'Send-only SES keys are IAM users in your AWS account under /sesame-send/.'}
                </p>
            </Card>
            {creating && <CreateSendCredential regions={regions} onClose={() => setCreating(false)} />}
            {created && revealed !== created.id && (
                <RevealSendCredential credential={created} onClose={() => setRevealed(created.id)} />
            )}
            {revoking && <RevokeSendCredential credential={revoking} onClose={() => setRevoking(null)} />}
        </>
    );
}

function CreateSendCredential({ regions, onClose }: { regions: Region[]; onClose: () => void }) {
    const { base } = useWorkspace();
    const form = useForm({ name: '', region: regions[0]?.region ?? '' });

    return (
        <FormDrawer
            title="New SES send-only key"
            onClose={onClose}
            onSubmit={() => form.post(`${base}/send-credentials`, { onSuccess: onClose })}
            submitLabel="Create SES key"
            submitting={form.processing}
        >
            <Field
                label="Name"
                placeholder="Billing service"
                autoFocus
                value={form.data.name}
                onChange={(event) => form.setData('name', event.target.value)}
                error={form.errors.name}
                hint="So you know which app uses it, like “Production app”."
            />
            {regions.length > 1 && (
                <SelectField
                    label="Region"
                    value={form.data.region}
                    onChange={(event) => form.setData('region', event.target.value)}
                    error={form.errors.region}
                    hint="The SES region this key sends from."
                >
                    {regions.map((region) => (
                        <option key={region.region} value={region.region}>
                            {region.region} — {regionName(region.region)}
                        </option>
                    ))}
                </SelectField>
            )}
        </FormDrawer>
    );
}

function RevealSendCredential({ credential, onClose }: { credential: CreatedSendCredential; onClose: () => void }) {
    const [tab, setTab] = useState<'env' | 'smtp'>('env');
    const copy = useCopy();
    const fromAddress = credential.from_address || 'hello@yourdomain.com';
    const envBlock = [
        'MAIL_MAILER=ses',
        `MAIL_FROM_ADDRESS=${fromAddress}`,
        `AWS_DEFAULT_REGION=${credential.region}`,
        ...(credential.configuration_set ? [`SES_CONFIGURATION_SET=${credential.configuration_set}`] : []),
        `AWS_ACCESS_KEY_ID=${credential.access_key_id}`,
        `AWS_SECRET_ACCESS_KEY=${credential.secret_access_key}`,
    ].join('\n');

    return (
        <Drawer title="New SES send-only key" onClose={onClose} footer={<Button onClick={onClose}>Done</Button>}>
            <div>
                <h2 className="m-0 font-display text-xl font-bold">✓ {credential.name} is ready</h2>
                <p className="mt-1 mb-0 text-ink-muted">Copy these into your app’s secrets now.</p>
            </div>
            <Tabs fullWidth options={{ env: 'AWS SDK / .env', smtp: 'SMTP' }} value={tab} onChange={setTab} />
            {tab === 'env' ? (
                <>
                    <div className="relative">
                        <pre className="m-0 overflow-x-auto rounded-control bg-panel px-3 py-2.5 pr-16 font-mono text-xs leading-relaxed break-all whitespace-pre-wrap text-panel-ink">
                            {envBlock}
                        </pre>
                        <Button
                            size="sm"
                            variant="secondary"
                            className="absolute top-2 right-2"
                            onClick={() => copy(envBlock, 'Copied .env block')}
                        >
                            Copy
                        </Button>
                    </div>
                    <KeyValueList
                        labelWidth="180px"
                        items={[
                            {
                                label: 'AWS_ACCESS_KEY_ID',
                                value: <CopyField value={credential.access_key_id} />,
                            },
                            {
                                label: 'AWS_SECRET_ACCESS_KEY',
                                value: <CopyField value={credential.secret_access_key} />,
                            },
                            {
                                label: 'AWS_DEFAULT_REGION',
                                value: <CopyField value={credential.region} />,
                            },
                            ...(credential.configuration_set
                                ? [
                                      {
                                          label: 'SES_CONFIGURATION_SET',
                                          value: <CopyField value={credential.configuration_set} />,
                                      },
                                  ]
                                : []),
                        ]}
                    />
                </>
            ) : (
                <KeyValueList
                    labelWidth="180px"
                    items={[
                        { label: 'Host', value: <CopyField value={credential.smtp_host} /> },
                        { label: 'Port', value: <CopyField value="587" /> },
                        { label: 'Username', value: <CopyField value={credential.access_key_id} /> },
                        { label: 'Password', value: <CopyField value={credential.smtp_password} /> },
                        ...(credential.configuration_set
                            ? [
                                  {
                                      label: 'X-SES-CONFIGURATION-SET',
                                      value: <CopyField value={credential.configuration_set} />,
                                  },
                              ]
                            : []),
                    ]}
                />
            )}
            <Notice tone="warn">
                <b>The secret access key and SMTP password are shown only once.</b> Once you close this, Sesame can’t
                show them again. If you lose them, create a new key.
            </Notice>
        </Drawer>
    );
}

function RevokeSendCredential({ credential, onClose }: { credential: SendCredential; onClose: () => void }) {
    const { base } = useWorkspace();
    const [processing, setProcessing] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const revoke = () =>
        router.delete(`${base}/send-credentials/${credential.id}`, {
            preserveScroll: true,
            onStart: () => {
                setError(null);
                setProcessing(true);
            },
            onSuccess: onClose,
            onError: (errors) => setError(errors.send_credential ?? 'Could not revoke this key. Try again.'),
            onFinish: () => setProcessing(false),
        });

    return (
        <Dialog
            title={`Revoke “${credential.name}”?`}
            lead="The AWS access key stops working the moment you revoke it."
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="danger" onClick={revoke} disabled={processing}>
                        Revoke key
                    </Button>
                </>
            }
        >
            <div className="flex items-center gap-2.5 rounded-control border border-line bg-subtle px-3 py-2.5 text-ui">
                <b>{credential.name}</b>
                <code className="font-mono text-xs text-ink-muted">{credential.access_key_id}</code>
                <span className="ml-auto text-xs text-ink-muted">{credential.region}</span>
            </div>
            {error && <Notice tone="bad">{error}</Notice>}
            <ul className="m-0 flex list-none flex-col gap-2 p-0 text-ui">
                <li className="flex gap-2">
                    <span className="text-bad">⊘</span>
                    Any app still using this key stops sending at once, and AWS refuses its requests.
                </li>
                <li className="flex gap-2">
                    <span className="text-bad">⚠</span>
                    This can’t be undone. To send again, create a new key and update your apps.
                </li>
            </ul>
        </Dialog>
    );
}
