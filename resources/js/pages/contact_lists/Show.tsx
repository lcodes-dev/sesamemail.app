import { InfiniteScroll, Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import Drawer from '@/components/Drawer';
import Field from '@/components/Field';
import ImportContacts from '@/components/ImportContacts';
import ListForm from '@/components/ListForm';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { Contact, ContactImport, ContactList, MemberCounts, MemberStatus, SenderOption } from '@/types';

type Member = Contact & { join: { status: MemberStatus; subscribed_at: string | null; created_at: string } };

interface Props {
    list: ContactList;
    members: { data: Member[] };
    counts: MemberCounts | null;
    import: ContactImport | null;
    senders: SenderOption[];
    can_manage: boolean;
}

const statusLabels: Record<MemberStatus, string> = {
    subscribed: 'Subscribed',
    pending: 'Confirming',
    unsubscribed: 'Unsubscribed',
};

export default function Show({ list, members, counts, import: latest, senders, can_manage }: Props) {
    const { base } = useWorkspace();
    const [drawer, setDrawer] = useState<'add' | 'import' | 'settings' | null>(null);
    const path = `${base}/contact-lists/${list.id}`;
    const filter = new URLSearchParams(window.location.search).get('status');

    return (
        <AppLayout title={list.name} parent={{ label: 'Audience', href: `${base}/contact-lists` }}>
            <PageHeader
                title={list.name}
                description={list.description}
                actions={
                    can_manage && (
                        <>
                            <Button variant="secondary" onClick={() => setDrawer('settings')}>
                                Settings
                            </Button>
                            <Button variant="secondary" onClick={() => setDrawer('import')}>
                                Import CSV
                            </Button>
                            <Button onClick={() => setDrawer('add')}>Add contact</Button>
                        </>
                    )
                }
            />

            <div className="flex flex-col gap-3">
                {latest && <ImportProgress latest={latest} />}
                <Card flush>
                    <div className="flex flex-wrap gap-1.5 border-b border-line px-3.5 py-2.5">
                        {([null, 'subscribed', 'pending', 'unsubscribed'] as const).map((status) => (
                            <Link
                                key={status ?? 'all'}
                                href={path}
                                data={status ? { status } : {}}
                                preserveScroll
                                className={`rounded-full px-2.5 py-1 text-[12.5px] font-semibold no-underline ${filter === status ? 'bg-ink text-page' : 'bg-fill text-ink'}`}
                            >
                                {status ? statusLabels[status] : 'Everyone'}
                                {status && counts && ` ${number(counts[status])}`}
                            </Link>
                        ))}
                    </div>
                    <InfiniteScroll
                        data="members"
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
                                    <th>Contact</th>
                                    <th>Status</th>
                                    <th className="max-sm:hidden">Added</th>
                                    {can_manage && <th />}
                                </tr>
                            </thead>
                            <tbody>
                                {members.data.map((member) => (
                                    <tr key={member.id}>
                                        <td>
                                            {member.email}
                                            {member.name && (
                                                <span className="ml-1.5 text-ink-muted">{member.name}</span>
                                            )}
                                            {member.status !== 'active' && (
                                                <span className="ml-1.5">
                                                    <Pill status={member.status}>{member.status}</Pill>
                                                </span>
                                            )}
                                        </td>
                                        <td>
                                            <Pill status={member.join.status}>{statusLabels[member.join.status]}</Pill>
                                        </td>
                                        <td className="whitespace-nowrap text-ink-muted max-sm:hidden">
                                            {dateTime(member.join.created_at)}
                                        </td>
                                        {can_manage && (
                                            <td className="text-right">
                                                <Button
                                                    variant="danger"
                                                    onClick={() =>
                                                        router.delete(`${path}/contacts/${member.id}`, {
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
                    {members.data.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nobody here yet.</p>}
                </Card>

                <Card title="Confirmation">
                    <p className="m-0 text-[13.5px] text-ink-muted">
                        {list.double_opt_in
                            ? `New contacts get a confirmation email from ${list.from_address} and join once they click the link.`
                            : 'New contacts join straight away.'}
                    </p>
                </Card>

                {can_manage && (
                    <div>
                        <Button variant="danger" onClick={() => router.delete(path)}>
                            Delete list
                        </Button>
                    </div>
                )}
            </div>

            {drawer === 'add' && <AddContact path={path} list={list} onClose={() => setDrawer(null)} />}
            {drawer === 'import' && <ImportContacts lists={[list]} onClose={() => setDrawer(null)} />}
            {drawer === 'settings' && <ListForm list={list} senders={senders} onClose={() => setDrawer(null)} />}
        </AppLayout>
    );
}

function AddContact({ path, list, onClose }: { path: string; list: ContactList; onClose: () => void }) {
    const form = useForm({ email: '', name: '', attested: false });
    const submit = () => form.post(`${path}/contacts`, { onSuccess: onClose });

    return (
        <Drawer
            title="Add a contact"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing}>
                        Add contact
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
                    label="Email"
                    type="email"
                    autoFocus
                    value={form.data.email}
                    onChange={(event) => form.setData('email', event.target.value)}
                    error={form.errors.email}
                />
                <Field
                    label="Name"
                    value={form.data.name}
                    onChange={(event) => form.setData('name', event.target.value)}
                    error={form.errors.name}
                />
                {list.double_opt_in && (
                    <label className="flex items-start gap-2.5 text-[13.5px]">
                        <input
                            type="checkbox"
                            className="mt-1"
                            checked={form.data.attested}
                            onChange={(event) => form.setData('attested', event.target.checked)}
                        />
                        <span>
                            <b className="block font-semibold">They already agreed to hear from you</b>
                            <span className="text-[12.5px] text-ink-muted">
                                Skips the confirmation email. Sesame records that you vouched for it.
                            </span>
                        </span>
                    </label>
                )}
            </form>
        </Drawer>
    );
}

function ImportProgress({ latest }: { latest: ContactImport }) {
    const running = latest.status === 'queued' || latest.status === 'running';
    usePollWhile(running, 2000, ['import', 'members', 'counts']);
    const skipped = [
        [latest.invalid, 'invalid'],
        [latest.duplicates, 'duplicates'],
        [latest.suppressed, 'suppressed or unsubscribed'],
    ].filter(([count]) => count);

    return (
        <Card title={`Import of ${latest.filename}`} actions={<Pill status={latest.status}>{latest.status}</Pill>}>
            <p className="m-0 text-[13.5px] text-ink-muted">
                {latest.error ??
                    `${number(latest.imported)} new, ${number(latest.updated)} already here` +
                        (latest.total ? ` of ${number(latest.total)} rows` : '') +
                        (skipped.length
                            ? `; skipped ${skipped.map(([count, what]) => `${number(Number(count))} ${what}`).join(', ')}`
                            : '') +
                        '.'}
            </p>
        </Card>
    );
}
