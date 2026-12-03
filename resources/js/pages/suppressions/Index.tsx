import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

interface Suppression {
    id: string;
    email: string;
    reason: 'bounce' | 'complaint' | 'manual';
    created_at: string;
}

interface Props {
    suppressions: Suppression[];
    account: { region: string; addresses: { email: string; reason: string }[] }[];
    can_manage: boolean;
}

const reasons = { bounce: 'Hard bounce', complaint: 'Complaint', manual: 'Added by hand' };

export default function Index({ suppressions, account, can_manage }: Props) {
    const { base } = useWorkspace();
    const [adding, setAdding] = useState(false);

    return (
        <AppLayout title="Suppression list">
            <PageHeader
                title="Suppression list"
                description="Sesame never sends to these addresses. Hard bounces and complaints are added automatically."
                actions={can_manage && <Button onClick={() => setAdding(true)}>Add address</Button>}
            />

            <div className="flex flex-col gap-3">
                <Card flush>
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Address</th>
                                <th>Why</th>
                                <th className="max-sm:hidden">Added</th>
                                {can_manage && <th />}
                            </tr>
                        </thead>
                        <tbody>
                            {suppressions.map((suppression) => (
                                <tr key={suppression.id}>
                                    <td className="font-semibold">{suppression.email}</td>
                                    <td>
                                        <Pill tone={suppression.reason === 'manual' ? 'neutral' : 'bad'}>
                                            {reasons[suppression.reason]}
                                        </Pill>
                                    </td>
                                    <td className="text-ink-muted max-sm:hidden">{dateTime(suppression.created_at)}</td>
                                    {can_manage && (
                                        <td className="text-right">
                                            <button
                                                type="button"
                                                className="cursor-pointer border-0 bg-transparent text-[12.5px] font-semibold text-ink-muted hover:text-ink"
                                                onClick={() =>
                                                    router.delete(`${base}/suppressions/${suppression.id}`, {
                                                        preserveScroll: true,
                                                    })
                                                }
                                            >
                                                Remove
                                            </button>
                                        </td>
                                    )}
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {suppressions.length === 0 && (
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

function AddAddress({ base, onClose }: { base: string; onClose: () => void }) {
    const form = useForm({ email: '' });
    const submit = () => form.post(`${base}/suppressions`, { onSuccess: onClose });

    return (
        <Drawer
            title="Suppress an address"
            description="Sesame won’t send anything to it from this workspace until you remove it."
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
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                <Field
                    label="Email address"
                    type="email"
                    autoFocus
                    value={form.data.email}
                    onChange={(event) => form.setData('email', event.target.value)}
                    error={form.errors.email}
                />
            </form>
        </Drawer>
    );
}
