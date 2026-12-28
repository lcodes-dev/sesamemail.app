import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField } from '@/components/ui/Field';
import ImportContacts from '@/components/marketing/ImportContacts';
import ListForm from '@/components/marketing/ListForm';
import PublishingCard from '@/components/marketing/PublishingCard';
import SegmentsCard from '@/components/marketing/Segments';
import Info from '@/components/ui/Info';
import LoadMore from '@/components/ui/LoadMore';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime, number } from '@/lib/format';
import { usePollWhile, useQuery, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type {
    Contact,
    ContactImport,
    ContactList,
    Feed,
    FilterOptions,
    MemberCounts,
    MemberStatus,
    Segment,
    SenderOption,
    SignupForm,
} from '@/types';

type Member = Contact & { join: { status: MemberStatus; subscribed_at: string | null; created_at: string } };

interface Props {
    list: ContactList;
    members: { data: Member[] };
    counts: MemberCounts | null;
    import: ContactImport | null;
    senders: SenderOption[];
    segments: Segment[];
    signup_form: SignupForm | null;
    feed: Feed | null;
    filter_options: FilterOptions;
}

const statusLabels: Record<MemberStatus, string> = {
    subscribed: 'Subscribed',
    pending: 'Confirming',
    unsubscribed: 'Unsubscribed',
};

export default function Show({
    list,
    members,
    counts,
    import: latest,
    senders,
    segments,
    signup_form,
    feed,
    filter_options,
}: Props) {
    const { base } = useWorkspace();
    const [drawer, setDrawer] = useState<'add' | 'import' | 'settings' | null>(null);
    const path = `${base}/contact-lists/${list.id}`;
    const filter = useQuery().get('status');

    return (
        <AppLayout title={list.name} parent={{ label: 'Audience', href: `${base}/contact-lists` }}>
            <PageHeader
                title={list.name}
                description={list.description}
                actions={
                    <>
                        <Button variant="secondary" onClick={() => setDrawer('settings')}>
                            Settings
                        </Button>
                        <Button variant="secondary" onClick={() => setDrawer('import')}>
                            Import CSV
                        </Button>
                        <Button onClick={() => setDrawer('add')}>Add contact</Button>
                    </>
                }
            />

            <div className="flex flex-col gap-3">
                {latest && <ImportProgress latest={latest} />}
                <SegmentsCard path={path} listId={list.id} segments={segments} options={filter_options} />
                <PublishingCard
                    list={list}
                    form={signup_form}
                    path={path}
                    feed={feed}
                    senders={senders}
                    segments={segments}
                />
                <Card flush>
                    <div className="flex flex-wrap gap-1.5 border-b border-line px-3.5 py-2.5">
                        {([null, 'subscribed', 'pending', 'unsubscribed'] as const).map((status) => (
                            <Link
                                key={status ?? 'all'}
                                href={path}
                                data={status ? { status } : {}}
                                preserveScroll
                                className={`rounded-full px-2.5 py-1 text-ui font-semibold no-underline ${filter === status ? 'bg-ink text-page' : 'bg-fill text-ink'}`}
                            >
                                {status ? statusLabels[status] : 'Everyone'}
                                {status && counts && ` ${number(counts[status])}`}
                            </Link>
                        ))}
                    </div>
                    <LoadMore data="members">
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Contact</th>
                                    <th>Status</th>
                                    <th className="max-sm:hidden">Added</th>
                                    <th />
                                </tr>
                            </thead>
                            <tbody>
                                {members.data.map((member) => (
                                    <tr key={member.id}>
                                        <td>
                                            <Link
                                                href={`${base}/contacts/${member.id}`}
                                                className="font-semibold text-ink"
                                            >
                                                {member.email}
                                            </Link>
                                            {member.name && (
                                                <span className="ml-1.5 text-ink-muted">{member.name}</span>
                                            )}
                                            {member.status !== 'active' && (
                                                <span className="ml-1.5">
                                                    <Pill status={member.status}>{label(member.status)}</Pill>
                                                </span>
                                            )}
                                        </td>
                                        <td>
                                            <Pill status={member.join.status}>{statusLabels[member.join.status]}</Pill>
                                        </td>
                                        <td className="whitespace-nowrap text-ink-muted max-sm:hidden">
                                            {dateTime(member.join.created_at)}
                                        </td>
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
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </LoadMore>
                    {members.data.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nobody here yet.</p>}
                </Card>

                <Card title="Confirmation">
                    <p className="m-0 text-ui text-ink-muted">
                        {list.double_opt_in
                            ? `New contacts get a confirmation email from ${list.from_address} and join once they click the link.`
                            : 'New contacts join straight away.'}
                    </p>
                </Card>

                <div>
                    <Button variant="danger" onClick={() => router.delete(path)}>
                        Delete list
                    </Button>
                </div>
            </div>

            {drawer === 'add' && <AddContact path={path} list={list} onClose={() => setDrawer(null)} />}
            {drawer === 'import' && <ImportContacts lists={[list]} onClose={() => setDrawer(null)} />}
            {drawer === 'settings' && <ListForm list={list} senders={senders} onClose={() => setDrawer(null)} />}
        </AppLayout>
    );
}

function AddContact({ path, list, onClose }: { path: string; list: ContactList; onClose: () => void }) {
    const form = useForm({ email: '', name: '', attested: false });

    return (
        <FormDrawer
            title="Add a contact"
            onClose={onClose}
            onSubmit={() => form.post(`${path}/contacts`, { onSuccess: onClose })}
            submitLabel="Add contact"
            submitting={form.processing}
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
                <CheckboxField
                    label="They already agreed to hear from you"
                    description="Skips the confirmation email. Sesame records that you vouched for it."
                    checked={form.data.attested}
                    onChange={(event) => form.setData('attested', event.target.checked)}
                />
            )}
        </FormDrawer>
    );
}

function ImportProgress({ latest }: { latest: ContactImport }) {
    const running = latest.status === 'queued' || latest.status === 'running';
    usePollWhile(running, 2000, ['import', 'members', 'counts']);
    const skipped = [
        [latest.invalid, 'invalid'],
        [latest.duplicates, 'duplicates'],
        [latest.suppressed, 'suppressed or unsubscribed'],
        [latest.flagged, 'that can’t get mail'],
    ].filter(([count]) => count);

    return (
        <Card
            title={`Import of ${latest.filename}`}
            actions={<Pill status={latest.status}>{label(latest.status)}</Pill>}
        >
            <p className="m-0 text-ui text-ink-muted">
                {latest.error ??
                    `${number(latest.imported)} new, ${number(latest.updated)} already here` +
                        (latest.total ? ` of ${number(latest.total)} rows` : '') +
                        (skipped.length
                            ? `; skipped ${skipped.map(([count, what]) => `${number(Number(count))} ${what}`).join(', ')}`
                            : '') +
                        '.'}
                {latest.flagged > 0 && (
                    <Info label="addresses left out">
                        {latest.flagged_examples?.map((email) => (
                            <span key={email} className="truncate">
                                {email}
                            </span>
                        ))}
                        {latest.flagged > 10 && <span>and {number(latest.flagged - 10)} more</span>}
                    </Info>
                )}
            </p>
        </Card>
    );
}
