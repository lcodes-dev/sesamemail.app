import { Link } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import ListForm from '@/components/ListForm';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { ContactList, MemberCounts, SenderOption } from '@/types';

interface Props {
    lists: ContactList[];
    counts: MemberCounts[];
    contacts: number;
    senders: SenderOption[];
    can_edit: boolean;
}

export default function Index({ lists, counts, contacts, senders, can_edit }: Props) {
    const { base } = useWorkspace();
    const [creating, setCreating] = useState(false);
    const countsOf = (id: string) => counts.find((count) => count.list_id === id);

    return (
        <AppLayout title="Audience">
            <PageHeader
                title="Audience"
                description={`${number(contacts)} contacts across your lists. Campaigns go to subscribed contacts only.`}
                actions={can_edit && <Button onClick={() => setCreating(true)}>New list</Button>}
            />

            <Card title="Lists" flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>List</th>
                            <th>Subscribed</th>
                            <th>Confirming</th>
                            <th className="max-sm:hidden">Double opt-in</th>
                        </tr>
                    </thead>
                    <tbody>
                        {lists.map((list) => (
                            <tr key={list.id}>
                                <td>
                                    <Link href={`${base}/contact-lists/${list.id}`} className="font-semibold">
                                        {list.name}
                                    </Link>
                                    {list.description && (
                                        <span className="block text-[12.5px] text-ink-muted">{list.description}</span>
                                    )}
                                </td>
                                <td className="tabular-nums">{number(countsOf(list.id)?.subscribed ?? 0)}</td>
                                <td className="tabular-nums">{number(countsOf(list.id)?.pending ?? 0)}</td>
                                <td className="max-sm:hidden">
                                    {list.double_opt_in ? <Pill tone="ok">On</Pill> : <Pill tone="neutral">Off</Pill>}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {lists.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No lists yet.</p>}
            </Card>

            {creating && <ListForm senders={senders} onClose={() => setCreating(false)} />}
        </AppLayout>
    );
}
