import { InfiniteScroll, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import AudienceTabs, { type AudienceCounts } from '@/components/AudienceTabs';
import Button from '@/components/Button';
import Card from '@/components/Card';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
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
    can_manage: boolean;
}

const reasons = {
    bounce: { label: 'Hard bounce', tone: 'bad' },
    complaint: { label: 'Complaint', tone: 'warn' },
    manual: { label: 'Added by hand', tone: 'neutral' },
} as const;

export default function Index({ tabs, suppressions, account, can_manage }: Props) {
    const { base } = useWorkspace();
    const [adding, setAdding] = useState(false);

    return (
        <AppLayout title="Audience">
            <PageHeader
                title="Audience"
                description="Sesame never sends to suppressed addresses. Hard bounces and complaints are added automatically."
                actions={can_manage && <Button onClick={() => setAdding(true)}>Add address</Button>}
            />
            <AudienceTabs current="suppressed" counts={tabs} />

            <div className="flex flex-col gap-3">
                <Card flush>
                    <InfiniteScroll
                        data="suppressions"
                        manual
                        next={({ loading, fetch, hasMore }) =>
                            hasMore && (
                                <div className="border-t border-line p-3 text-center">
                                    <Button variant="secondary" onClick={fetch} disabled={loading}>
                                        {loading ? 'Loading…' : 'Load more'}
                                    </Button>
                                </div>
                            )
                        }
                    >
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Address</th>
                                    <th>Why</th>
                                    <th className="max-md:hidden">How it got here</th>
                                    <th className="max-sm:hidden">Added</th>
                                    {can_manage && <th aria-label="Actions" />}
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
                                        {can_manage && (
                                            <td className="text-right">
                                                <Button
                                                    variant="secondary"
                                                    className="h-8 px-2.5 text-[12.5px]"
                                                    onClick={() =>
                                                        router.delete(`${base}/suppressions/${suppression.id}`, {
                                                            preserveScroll: true,
                                                        })
                                                    }
                                                >
                                                    Remove
                                                </Button>
                                            </td>
                                        )}
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </InfiniteScroll>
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

function AddAddress({ base, onClose }: { base: string; onClose: () => void }) {
    const form = useForm({ email: '', note: '' });
    const submit = () => form.post(`${base}/suppressions`, { onSuccess: onClose });

    return (
        <Drawer
            title="Suppress an address"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Suppress
                    </Button>
                </>
            }
        >
            <form
                className="flex flex-col gap-3.5"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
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
            </form>
        </Drawer>
    );
}
