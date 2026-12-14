import { Link } from '@inertiajs/react';
import { useState } from 'react';

import AudienceTabs, { type AudienceCounts } from '@/components/marketing/AudienceTabs';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import ImportContacts from '@/components/marketing/ImportContacts';
import ListForm from '@/components/marketing/ListForm';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { ContactList, MemberCounts, SenderOption } from '@/types';

interface Props {
    tabs: AudienceCounts;
    lists: ContactList[];
    counts: MemberCounts[];
    senders: SenderOption[];
    can_manage: boolean;
}

export default function Index({ tabs, lists, counts, senders, can_manage }: Props) {
    const { base } = useWorkspace();
    const [drawer, setDrawer] = useState<'list' | 'import' | null>(null);
    const countsOf = (id: string) => counts.find((count) => count.list_id === id);
    const allConfirm = lists.length > 0 && lists.every((list) => list.double_opt_in);

    return (
        <AppLayout title="Audience">
            <PageHeader
                title="Audience"
                description={
                    allConfirm
                        ? 'Double opt-in is on for every list: new people confirm by email before they get campaigns.'
                        : 'Your lists and who’s on them. Campaigns go to subscribed contacts only.'
                }
                actions={
                    can_manage && (
                        <>
                            {lists.length > 0 && (
                                <Button variant="secondary" onClick={() => setDrawer('list')}>
                                    New list
                                </Button>
                            )}
                            <Button onClick={() => setDrawer(lists.length > 0 ? 'import' : 'list')}>
                                {lists.length > 0 ? 'Import contacts' : 'New list'}
                            </Button>
                        </>
                    )
                }
            />
            <AudienceTabs current="lists" counts={tabs} />

            <Card flush>
                {lists.length === 0 ? (
                    <p className="m-0 px-3.5 py-4 text-ink-muted">
                        No lists yet. A list holds the people a campaign goes to, with their consent; make one, then
                        import contacts or add them as they sign up.
                    </p>
                ) : (
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>List</th>
                                <th className="text-right!">Subscribed</th>
                                <th className="text-right!">Confirming</th>
                                <th className="max-sm:hidden">Double opt-in</th>
                            </tr>
                        </thead>
                        <tbody>
                            {lists.map((list) => (
                                <tr key={list.id}>
                                    <td>
                                        <Link
                                            href={`${base}/contact-lists/${list.id}`}
                                            className="font-semibold text-ink"
                                        >
                                            {list.name}
                                        </Link>
                                    </td>
                                    <td className="text-right tabular-nums">
                                        {number(countsOf(list.id)?.subscribed ?? 0)}
                                    </td>
                                    <td className="text-right tabular-nums">
                                        {number(countsOf(list.id)?.pending ?? 0)}
                                    </td>
                                    <td className="max-sm:hidden">
                                        {list.double_opt_in ? (
                                            <Pill tone="ok">On</Pill>
                                        ) : (
                                            <Pill tone="neutral">Off</Pill>
                                        )}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                )}
            </Card>

            {drawer === 'list' && <ListForm senders={senders} onClose={() => setDrawer(null)} />}
            {drawer === 'import' && <ImportContacts lists={lists} onClose={() => setDrawer(null)} />}
        </AppLayout>
    );
}
