import { router, useForm } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import AudienceTabs, { type AudienceCounts } from '@/components/marketing/AudienceTabs';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import LoadMore from '@/components/ui/LoadMore';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { ago, clock, day, number, plural } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';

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

interface SyncRegion {
    region: string;
    synced_at: string | null;
    sync_error: string | null;
    permission_error: boolean;
    remote_count: number | null;
}

interface Filters {
    q: string;
    reason: '' | 'bounce' | 'complaint' | 'manual';
}

interface Counts {
    total: number;
    bounce: number;
    complaint: number;
    manual: number;
}

interface Props {
    tabs: AudienceCounts;
    suppressions: { data: Suppression[] };
    filters: Filters;
    counts: Counts;
    sync_regions: SyncRegion[];
    update_permissions_url: string | null;
}

const reasons = {
    bounce: { label: 'Hard bounce', tone: 'bad' },
    complaint: { label: 'Complaint', tone: 'warn' },
    manual: { label: 'Added by hand', tone: 'neutral' },
} as const;

export default function Index({ tabs, suppressions, filters, counts, sync_regions, update_permissions_url }: Props) {
    const { base } = useWorkspace();
    const query = useQuery();
    const [adding, setAdding] = useState(false);
    const [importing, setImporting] = useState(false);
    const [syncing, setSyncing] = useState(false);
    const filter = (changes: Record<string, string | null>) => {
        const params = Object.fromEntries(query);
        delete params.page;
        for (const [key, value] of Object.entries(changes)) {
            if (value) {
                params[key] = value;
            } else {
                delete params[key];
            }
        }
        router.get(`${base}/suppressions`, params, { preserveState: true, preserveScroll: true, replace: true });
    };
    const reason = filters.reason;
    const syncNow = () => {
        setSyncing(true);
        router.post(`${base}/suppressions/sync`, {}, { preserveScroll: true, onFinish: () => setSyncing(false) });
    };

    return (
        <AppLayout title="Audience">
            <PageHeader
                title="Audience"
                description="Sesame never sends to suppressed addresses. Hard bounces and complaints are added automatically, and changes sync with your enabled AWS SES regions."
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
                {sync_regions.length > 0 && (
                    <Card
                        flush
                        title="AWS SES sync"
                        description="Sesame keeps this list in step with the suppression list in your AWS account."
                        actions={
                            <Button variant="secondary" size="sm" onClick={syncNow} disabled={syncing}>
                                {syncing ? 'Syncing…' : 'Sync now'}
                            </Button>
                        }
                    >
                        <div className="divide-y divide-divider">
                            {sync_regions.map((region) => (
                                <div
                                    key={region.region}
                                    className="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-3.5 py-2.5 text-ui"
                                >
                                    <code className="font-mono text-xs font-semibold">{region.region}</code>
                                    {region.sync_error ? (
                                        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1">
                                            <Pill tone="bad">Sync problem</Pill>
                                            <span className="text-bad">{region.sync_error}</span>
                                            {update_permissions_url && region.permission_error && (
                                                <a
                                                    href={update_permissions_url}
                                                    target="_blank"
                                                    rel="noreferrer"
                                                    className="font-semibold text-ink underline"
                                                >
                                                    Update permissions ↗
                                                </a>
                                            )}
                                        </div>
                                    ) : (
                                        <span className="flex-1 text-ink-muted">
                                            {region.synced_at
                                                ? `Synced ${ago(region.synced_at)} · ${plural(region.remote_count ?? 0, 'address')}`
                                                : 'Not synced yet'}
                                        </span>
                                    )}
                                </div>
                            ))}
                        </div>
                    </Card>
                )}

                <Card flush>
                    <div className="flex flex-wrap items-center gap-1.5 border-b border-line px-3 py-2.5">
                        <Chip active={!reason} count={counts.total} onClick={() => filter({ reason: null })}>
                            All
                        </Chip>
                        <Chip
                            active={reason === 'bounce'}
                            count={counts.bounce}
                            onClick={() => filter({ reason: reason === 'bounce' ? null : 'bounce' })}
                        >
                            Hard bounce
                        </Chip>
                        <Chip
                            active={reason === 'complaint'}
                            count={counts.complaint}
                            onClick={() => filter({ reason: reason === 'complaint' ? null : 'complaint' })}
                        >
                            Complaint
                        </Chip>
                        <Chip
                            active={reason === 'manual'}
                            count={counts.manual}
                            onClick={() => filter({ reason: reason === 'manual' ? null : 'manual' })}
                        >
                            Added by hand
                        </Chip>
                        <div className="w-full sm:ml-auto sm:w-auto">
                            <Search base={base} value={filters.q} reason={reason} />
                        </div>
                    </div>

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
                                                title="Remove from Sesame and your enabled AWS SES regions"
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
                        <p className="m-0 px-3.5 py-4 text-ink-muted">
                            {filters.q || filters.reason ? 'No suppressed addresses match.' : 'Nobody is suppressed.'}
                        </p>
                    )}
                </Card>
            </div>

            {adding && <AddAddress base={base} onClose={() => setAdding(false)} />}
            {importing && <ImportAddresses base={base} onClose={() => setImporting(false)} />}
        </AppLayout>
    );
}

function Chip({
    active,
    count,
    onClick,
    children,
}: {
    active: boolean;
    count: number;
    onClick: () => void;
    children: React.ReactNode;
}) {
    return (
        <button
            type="button"
            aria-pressed={active}
            onClick={onClick}
            className="min-h-8 cursor-pointer rounded-full border border-line bg-surface px-3 text-ui font-semibold text-ink aria-pressed:border-ink aria-pressed:bg-ink aria-pressed:text-page"
        >
            {children} <span className="font-normal opacity-70">{number(count)}</span>
        </button>
    );
}

function Search({ base, value, reason }: { base: string; value: string; reason: string }) {
    const [text, setText] = useState(value);
    const find = useEffectEvent((q: string) => {
        const params: Record<string, string> = {};
        if (q) {
            params.q = q;
        }
        if (reason) {
            params.reason = reason;
        }
        router.get(`${base}/suppressions`, params, { preserveState: true, preserveScroll: true, replace: true });
    });

    useEffect(() => {
        if (text.trim() === value) {
            return;
        }
        const timer = setTimeout(() => find(text.trim()), 300);

        return () => clearTimeout(timer);
    }, [text, value]);

    return (
        <label className="flex h-9 w-full items-center gap-2 rounded-control border border-line bg-surface px-2.5 text-ui focus-within:border-primary sm:h-8 sm:w-56">
            <Icon name="search" className="size-3.5 flex-none text-ink-muted" />
            <input
                type="search"
                aria-label="Search addresses"
                placeholder="Search addresses"
                value={text}
                onChange={(event) => setText(event.target.value)}
                className="w-full min-w-0 border-0 bg-transparent p-0 text-ui outline-none placeholder:text-ink-muted"
            />
        </label>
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
                    service work as they are, and they sync with your enabled AWS SES regions.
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
                hint="Sesame won’t send anything to this address from this workspace until it’s removed. Changes sync with your enabled AWS SES regions."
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
