import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import AudienceTabs, { type AudienceCounts } from '@/components/marketing/AudienceTabs';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import LoadMore from '@/components/ui/LoadMore';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { day, clock } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

interface Suppression {
    id: string;
    email: string;
    reason: 'bounce' | 'complaint' | 'manual';
    detail: string | null;
    source_email: string | null;
    added_by: string | null;
    note: string | null;
    created_at: string;
}

interface Props {
    tabs: AudienceCounts;
    suppressions: { data: Suppression[] };
    account: { region: string; addresses: { email: string; reason: string }[] }[];
}

const reasons = {
    bounce: { label: 'Hard bounce', tone: 'bad' },
    complaint: { label: 'Complaint', tone: 'warn' },
    manual: { label: 'Added by hand', tone: 'neutral' },
} as const;

export default function Index({ tabs, suppressions, account }: Props) {
    const { base } = useWorkspace();
    const [adding, setAdding] = useState(false);
    const [importing, setImporting] = useState(false);

    return (
        <AppLayout title="Audience">
            <PageHeader
                title="Audience"
                description="Sesame never sends to suppressed addresses. Hard bounces and complaints are added automatically."
                actions={
                    <>
                        <Button variant="secondary" onClick={() => setImporting(true)}>
                            Import CSV
                        </Button>
                        <Button onClick={() => setAdding(true)}>Add address</Button>
                    </>
                }
            />
            <AudienceTabs current="suppressed" counts={tabs} />

            <div className="flex flex-col gap-3">
                <Card flush>
                    <LoadMore data="suppressions">
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Address</th>
                                    <th>Why</th>
                                    <th className="max-md:hidden">How it got here</th>
                                    <th className="max-sm:hidden">Added</th>
                                    <th aria-label="Actions" />
                                </tr>
                            </thead>
                            <tbody>
                                {suppressions.data.map((suppression) => (
                                    <tr key={suppression.id}>
                                        <td className="font-semibold">{suppression.email}</td>
                                        <td>
                                            <Pill tone={reasons[suppression.reason].tone}>
                                                {reasons[suppression.reason].label}
                                            </Pill>
                                        </td>
                                        <td className="text-ink-muted max-md:hidden">{origin(suppression)}</td>
                                        <td className="whitespace-nowrap text-ink-muted max-sm:hidden">
                                            {day(suppression.created_at)}, {clock(suppression.created_at)}
                                        </td>
                                        <td className="text-right">
                                            <Button
                                                variant="secondary"
                                                size="sm"
                                                onClick={() =>
                                                    router.delete(`${base}/suppressions/${suppression.id}`, {
                                                        preserveScroll: true,
                                                    })
                                                }
                                            >
                                                Remove
                                            </Button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </LoadMore>
                    {suppressions.data.length === 0 && (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">Nobody is suppressed.</p>
                    )}
                </Card>

                {account.map((list) => (
                    <Card
                        key={list.region}
                        title={`Your AWS account’s list in ${list.region}`}
                        description="SES skips these for every email from your account, direct sends included."
                        flush
                    >
                        <table className="data-table">
                            <tbody>
                                {list.addresses.map((address) => (
                                    <tr key={address.email}>
                                        <td>{address.email}</td>
                                        <td className="text-ink-muted capitalize">{address.reason.toLowerCase()}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                        {list.addresses.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Empty.</p>}
                    </Card>
                ))}
            </div>

            {adding && <AddAddress base={base} onClose={() => setAdding(false)} />}
            {importing && <ImportAddresses base={base} onClose={() => setImporting(false)} />}
        </AppLayout>
    );
}

function origin(suppression: Suppression) {
    if (suppression.reason === 'manual') {
        return [suppression.added_by ?? 'Added through the API', suppression.note && `“${suppression.note}”`]
            .filter(Boolean)
            .join(' · ');
    }

    return [suppression.detail, suppression.source_email].filter(Boolean).join(' · ');
}

function ImportAddresses({ base, onClose }: { base: string; onClose: () => void }) {
    const form = useForm<{ file: File | null }>({ file: null });

    return (
        <FormDrawer
            title="Import suppressed addresses"
            onClose={onClose}
            onSubmit={() => form.post(`${base}/suppressions/imports`, { forceFormData: true, onSuccess: onClose })}
            submitLabel="Import"
            submitting={form.processing}
            disabled={!form.data.file}
        >
            <label className="flex flex-col gap-1.5 text-ui">
                <b className="font-semibold">CSV file</b>
                <input
                    type="file"
                    accept=".csv,.txt,text/csv"
                    onChange={(event) => form.setData('file', event.target.files?.[0] ?? null)}
                />
                <span className="text-ink-muted">
                    One address on each row. The bounces, complaints and unsubscribes you export from another email
                    service work as they are.
                </span>
                {form.errors.file && <span className="text-bad">{form.errors.file}</span>}
            </label>
        </FormDrawer>
    );
}

function AddAddress({ base, onClose }: { base: string; onClose: () => void }) {
    const form = useForm({ email: '', note: '' });

    return (
        <FormDrawer
            title="Suppress an address"
            onClose={onClose}
            onSubmit={() => form.post(`${base}/suppressions`, { onSuccess: onClose })}
            submitLabel="Suppress"
            submitting={form.processing}
        >
            <Field
                label="Email address"
                type="email"
                placeholder="name@example.com"
                autoFocus
                value={form.data.email}
                onChange={(event) => form.setData('email', event.target.value)}
                error={form.errors.email}
                hint="Sesame won’t send anything to this address from this workspace until it’s removed."
            />
            <Field
                label="Note (optional)"
                placeholder="Asked not to be emailed"
                value={form.data.note}
                onChange={(event) => form.setData('note', event.target.value)}
                error={form.errors.note}
            />
        </FormDrawer>
    );
}
