import { useForm, usePage, usePoll } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import Field from '@/components/Field';
import Modal from '@/components/Modal';
import Pill from '@/components/Pill';
import QuotaBar from '@/components/QuotaBar';
import AppLayout from '@/layouts/AppLayout';
import type { ConnectionRegion } from '@/types';

interface Props {
    connected: boolean;
    account_id: string | null;
    regions: ConnectionRegion[];
    identities: Record<string, number>;
    can_manage: boolean;
    can_request: boolean;
}

const statusLabels = {
    enabling: 'Enabling…',
    sandbox: 'Sandbox',
    review: 'Under review',
    production: 'Production',
    failed: 'Failed',
};

const simulator = [
    'success@simulator.amazonses.com',
    'bounce@simulator.amazonses.com',
    'complaint@simulator.amazonses.com',
];

export default function Index({ connected, account_id, regions, identities, can_manage, can_request }: Props) {
    const { workspace } = usePage().props;
    const [requesting, setRequesting] = useState<string | null>(null);
    const reviewing = regions.some((region) => region.status === 'review');

    const { start, stop } = usePoll(10000, { only: ['regions'] }, { autoStart: reviewing });
    useEffect(() => (reviewing ? start() : stop()), [reviewing, start, stop]);

    if (!workspace) {
        return null;
    }

    const base = `/w/${workspace.slug}`;

    return (
        <AppLayout title="Regions & access">
            <div className="mb-[22px] flex flex-wrap items-end justify-between gap-4">
                <div>
                    <h1 className="m-0">Regions & access</h1>
                    <p className="mt-1 text-ink-muted">
                        Each region is a separate SES account with its own quota, sandbox status and reputation.
                    </p>
                </div>
                {connected && can_manage && (
                    <ButtonLink href={`${base}/aws-connections/create`} variant="secondary">
                        Enable a region
                    </ButtonLink>
                )}
            </div>

            {!connected ? (
                <Card
                    title="Connect your AWS account"
                    description="Regions appear here once Sesame can reach SES in your account."
                    footer={
                        can_manage && <ButtonLink href={`${base}/aws-connections/create`}>Start onboarding</ButtonLink>
                    }
                />
            ) : (
                <div className="flex flex-col gap-4">
                    <dl className="m-0 flex flex-wrap gap-x-8 gap-y-2 rounded-card border border-line bg-surface px-5 py-3.5 text-[13px]">
                        {[
                            ['AWS account', account_id ?? '—'],
                            ['Regions', String(regions.length)],
                            ['In production', String(regions.filter((r) => r.status === 'production').length)],
                        ].map(([label, value]) => (
                            <div key={label} className="flex gap-2">
                                <dt className="text-ink-muted">{label}</dt>
                                <dd className="m-0 font-mono text-xs leading-5">{value}</dd>
                            </div>
                        ))}
                    </dl>

                    <div className="grid grid-cols-[repeat(auto-fill,minmax(300px,1fr))] gap-4">
                        {regions.map((region) => (
                            <RegionCard
                                key={region.id}
                                region={region}
                                identities={identities[region.region] ?? 0}
                                onRequest={can_request ? () => setRequesting(region.region) : undefined}
                            />
                        ))}
                    </div>
                </div>
            )}

            {requesting && <RequestAccess region={requesting} base={base} onClose={() => setRequesting(null)} />}
        </AppLayout>
    );
}

function RegionCard({
    region,
    identities,
    onRequest,
}: {
    region: ConnectionRegion;
    identities: number;
    onRequest?: () => void;
}) {
    return (
        <Card
            title={region.region}
            actions={<Pill status={region.status}>{statusLabels[region.status]}</Pill>}
            footer={
                region.status === 'sandbox' &&
                onRequest && (
                    <Button variant="secondary" onClick={onRequest}>
                        Request production access
                    </Button>
                )
            }
        >
            <div className="flex flex-col gap-3 text-xs">
                <QuotaBar label="Sent · 24 h" used={region.sent_24h} max={region.max_24h} />
                <div className="flex justify-between">
                    <span className="text-ink-muted">Max rate</span>
                    <span className="font-medium tabular-nums">{region.max_rate} / s</span>
                </div>
                <div className="flex justify-between">
                    <span className="text-ink-muted">Domains & addresses</span>
                    <span className="font-medium tabular-nums">{identities}</span>
                </div>
                {region.enforcement_status && region.enforcement_status !== 'HEALTHY' && (
                    <p className="text-[12.5px] text-bad">AWS enforcement status: {region.enforcement_status}</p>
                )}
                {region.wiring_error && <p className="text-[12.5px] text-bad">{region.wiring_error}</p>}
                <Review region={region} />
            </div>
        </Card>
    );
}

function Review({ region }: { region: ConnectionRegion }) {
    if (region.status === 'review') {
        return (
            <p className="text-[12.5px] text-info">
                AWS is reviewing the request{region.pa_case_id && ` (case ${region.pa_case_id})`}. Sesame checks
                regularly and updates the quota once it's granted.
            </p>
        );
    }
    if (region.status !== 'sandbox') {
        return null;
    }

    return (
        <div className="flex flex-col gap-1.5 text-[12.5px]">
            {region.pa_review_status === 'denied' && (
                <p className="text-bad">
                    AWS turned the request down{region.pa_case_id && ` (case ${region.pa_case_id})`}. Reply in the AWS
                    Support Center, or send a new request with more detail.
                </p>
            )}
            {region.pa_review_status === 'failed' && (
                <p className="text-bad">The request couldn't be sent. Try again.</p>
            )}
            <p className="text-warn">
                Sandbox: you can only send to verified addresses and the SES mailbox simulator, such as{' '}
                {simulator.map((address, index) => (
                    <span key={address}>
                        {index > 0 && ', '}
                        <span className="font-mono">{address}</span>
                    </span>
                ))}
                .
            </p>
        </div>
    );
}

function RequestAccess({ region, base, onClose }: { region: string; base: string; onClose: () => void }) {
    const form = useForm({
        region,
        mail_type: 'transactional',
        website_url: '',
        use_case: '',
        contacts: '',
        follows_aws_policy: false,
        handles_bounces: false,
    });
    const submit = () => {
        form.transform((data) => ({
            ...data,
            contacts: data.contacts
                .split(/[\s,]+/)
                .map((contact) => contact.trim())
                .filter(Boolean),
        }));
        form.post(`${base}/production-access-requests`, { onSuccess: onClose, preserveScroll: true });
    };
    const errors = form.errors as Record<string, string | undefined>;
    const contactError = Object.entries(errors).find(([key]) => key.startsWith('contacts'))?.[1];

    return (
        <Modal
            title={`Request production access in ${region}`}
            description="AWS support reviews the request, usually within a day. Out of the sandbox you can send to anyone, within your quota."
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Send request
                    </Button>
                </>
            }
        >
            {errors.region && <p className="text-xs text-bad">{errors.region}</p>}
            <div className="flex flex-col gap-1.5">
                <span className="text-[12.5px] font-medium">Mail type</span>
                <div className="flex gap-2">
                    {(['transactional', 'marketing'] as const).map((type) => (
                        <Button
                            key={type}
                            variant={form.data.mail_type === type ? 'primary' : 'secondary'}
                            onClick={() => form.setData('mail_type', type)}
                        >
                            {type === 'transactional' ? 'Transactional' : 'Marketing'}
                        </Button>
                    ))}
                </div>
            </div>
            <Field
                label="Website URL"
                type="url"
                placeholder="https://acme.io"
                value={form.data.website_url}
                onChange={(event) => form.setData('website_url', event.target.value)}
                error={errors.website_url}
            />
            <label className="flex flex-col gap-1.5">
                <span className="text-[12.5px] font-medium">Use case</span>
                <textarea
                    rows={5}
                    className={`rounded-lg border bg-surface px-3 py-2 text-sm outline-none focus:border-ink ${errors.use_case ? 'border-bad' : 'border-field'}`}
                    placeholder="What you send, to whom, how recipients opt in, and how you handle bounces and complaints."
                    value={form.data.use_case}
                    onChange={(event) => form.setData('use_case', event.target.value)}
                />
                <span className={`text-xs ${errors.use_case ? 'text-bad' : 'text-ink-muted'}`}>
                    {errors.use_case ?? `${form.data.use_case.length} / 60 characters minimum`}
                </span>
            </label>
            <Field
                label="Additional contacts (optional)"
                placeholder="ops@acme.io, cto@acme.io"
                value={form.data.contacts}
                onChange={(event) => form.setData('contacts', event.target.value)}
                error={contactError}
                hint="AWS emails these addresses about the review."
            />
            {(
                [
                    [
                        'follows_aws_policy',
                        'I only send to recipients who asked for my email, as the AWS Acceptable Use Policy requires.',
                    ],
                    [
                        'handles_bounces',
                        'I stop sending to addresses that bounce or complain. Sesame suppresses them automatically.',
                    ],
                ] as const
            ).map(([field, label]) => (
                <label key={field} className="flex items-start gap-2 text-[13px]">
                    <input
                        type="checkbox"
                        className="mt-0.5"
                        checked={form.data[field]}
                        onChange={(event) => form.setData(field, event.target.checked)}
                    />
                    <span>
                        {label}
                        {errors[field] && <span className="block text-xs text-bad">{errors[field]}</span>}
                    </span>
                </label>
            ))}
        </Modal>
    );
}
