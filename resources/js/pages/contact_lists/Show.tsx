import { router, useForm } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import ArchiveTab from '@/components/marketing/ArchiveTab';
import BlogNewsletter from '@/components/marketing/BlogNewsletter';
import ImportContacts from '@/components/marketing/ImportContacts';
import ListForm from '@/components/marketing/ListForm';
import ListPeople, { type Member } from '@/components/marketing/ListPeople';
import SignupFormTab from '@/components/marketing/SignupFormTab';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Dialog from '@/components/ui/Dialog';
import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField } from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import Info from '@/components/ui/Info';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import Tabs from '@/components/ui/Tabs';
import AppLayout from '@/layouts/AppLayout';
import { number, people as peopleOf, plural } from '@/lib/format';
import { usePollWhile, useQuery, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type {
    Automation,
    ContactImport,
    ContactList,
    Feed,
    FilterOptions,
    MemberCounts,
    Segment,
    SenderOption,
    SignupForm,
} from '@/types';

interface Props {
    list: ContactList;
    members: { data: Member[] };
    counts: MemberCounts | null;
    import: ContactImport | null;
    senders: SenderOption[];
    segments: Segment[];
    signup_form: SignupForm | null;
    welcome: Pick<Automation, 'id' | 'name' | 'status'> | null;
    /** Whether campaigns can be made from a blog's posts here. */
    blog: boolean;
    feed: Feed | null;
    filter_options: FilterOptions;
    errors: Partial<Record<string, string>>;
}

const allTabs = { people: 'People', form: 'Sign-up form', archive: 'Archive', blog: 'From your blog' };
type Tab = keyof typeof allTabs;

export default function Show({
    list,
    members,
    counts,
    import: latest,
    senders,
    segments,
    signup_form,
    welcome,
    blog,
    feed,
    filter_options,
    errors,
}: Props) {
    const { base } = useWorkspace();
    const asked = useQuery().get('tab');
    const tabs = Object.entries(allTabs).filter(([key]) => key !== 'blog' || blog) as [Tab, string][];
    const [tab, setTab] = useState<Tab>(tabs.find(([key]) => key === asked)?.[0] ?? 'people');
    const [open, setOpen] = useState<'add' | 'settings' | 'delete' | null>(null);
    const path = `${base}/contact-lists/${list.id}`;
    const people = counts ? counts.subscribed + counts.pending : 0;

    return (
        <AppLayout title={list.name} parent={{ label: 'Audience', href: `${base}/contact-lists` }}>
            <PageHeader
                title={list.name}
                description={peopleOf(people)}
                actions={
                    <>
                        {tab === 'people' && people > 0 && <Search path={path} />}
                        <Menu
                            label="More for this list"
                            items={[
                                { label: 'List settings', onSelect: () => setOpen('settings') },
                                { label: 'Delete list', danger: true, onSelect: () => setOpen('delete') },
                            ]}
                        />
                        {tab === 'people' && <Button onClick={() => setOpen('add')}>Add people</Button>}
                    </>
                }
            />
            <nav className="mb-3 flex gap-1 overflow-x-auto border-b border-line">
                {tabs.map(([key, name]) => (
                    <button
                        key={key}
                        type="button"
                        aria-current={key === tab ? 'page' : undefined}
                        onClick={() => setTab(key)}
                        className="cursor-pointer border-0 border-b-2 border-transparent bg-transparent px-2.5 py-2 text-ui font-semibold whitespace-nowrap text-ink-muted hover:text-ink aria-[current=page]:border-ink aria-[current=page]:text-ink"
                    >
                        {name}
                    </button>
                ))}
            </nav>

            <div className="flex flex-col gap-3">
                {errors.list && <Notice tone="bad">{errors.list}</Notice>}
                {tab === 'people' && (
                    <>
                        {latest && isNews(latest) && <ImportProgress latest={latest} />}
                        <ListPeople
                            list={list}
                            path={path}
                            members={members.data}
                            counts={counts}
                            segments={segments}
                            options={filter_options}
                            onAdd={() => setOpen('add')}
                            onForm={() => setTab('form')}
                        />
                    </>
                )}
                {tab === 'form' && <SignupFormTab list={list} form={signup_form} path={path} welcome={welcome} />}
                {tab === 'archive' && <ArchiveTab list={list} path={path} />}
                {tab === 'blog' && <BlogNewsletter feed={feed} path={path} senders={senders} segments={segments} />}
            </div>

            {open === 'add' && <AddPeople path={path} list={list} onClose={() => setOpen(null)} />}
            {open === 'settings' && <ListForm list={list} senders={senders} onClose={() => setOpen(null)} />}
            {open === 'delete' && (
                <Dialog
                    title={`Delete ${list.name}?`}
                    lead="Its people stay in Sesame, but nobody is on this list anymore."
                    onClose={() => setOpen(null)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setOpen(null)}>
                                Cancel
                            </Button>
                            <Button
                                variant="danger"
                                onClick={() => router.delete(path, { onFinish: () => setOpen(null) })}
                            >
                                Delete
                            </Button>
                        </>
                    }
                />
            )}
        </AppLayout>
    );
}

/** An import is worth showing while it runs, and for a day after. */
function isNews({ finished_at }: ContactImport) {
    return !finished_at || Date.now() - new Date(finished_at).getTime() < 86_400_000;
}

function Search({ path }: { path: string }) {
    const query = useQuery();
    const kept = query.get('q') ?? '';
    const [text, setText] = useState(kept);
    const find = useEffectEvent(() => {
        const filters = { status: query.get('status'), segment: query.get('segment'), q: text.trim() };
        router.get(path, Object.fromEntries(Object.entries(filters).filter(([, value]) => value)), {
            preserveState: true,
            preserveScroll: true,
            replace: true,
        });
    });

    useEffect(() => {
        if (text.trim() === kept) {
            return;
        }
        const timer = setTimeout(find, 300);

        return () => clearTimeout(timer);
    }, [text, kept]);

    return (
        <label className="flex h-9 w-52 items-center gap-2 rounded-control border border-line bg-surface px-2.5 text-ui focus-within:border-primary max-sm:w-36">
            <Icon name="search" className="size-3.5 flex-none text-ink-muted" />
            <input
                type="search"
                aria-label="Search people"
                placeholder="Search people"
                value={text}
                onChange={(event) => setText(event.target.value)}
                className="w-full min-w-0 border-0 bg-transparent p-0 text-ui outline-none placeholder:text-ink-muted"
            />
        </label>
    );
}

function AddPeople({ path, list, onClose }: { path: string; list: ContactList; onClose: () => void }) {
    const [way, setWay] = useState<'one' | 'file'>('one');
    const ways = <Tabs fullWidth options={{ one: 'One person', file: 'CSV file' }} value={way} onChange={setWay} />;

    return way === 'one' ? (
        <AddContact path={path} list={list} tabs={ways} onClose={onClose} />
    ) : (
        <ImportContacts lists={[list]} title="Add people" tabs={ways} onClose={onClose} />
    );
}

function AddContact({
    path,
    list,
    tabs,
    onClose,
}: {
    path: string;
    list: ContactList;
    tabs: React.ReactNode;
    onClose: () => void;
}) {
    const form = useForm({ email: '', name: '', attested: false });

    return (
        <FormDrawer
            title="Add people"
            onClose={onClose}
            onSubmit={() => form.post(`${path}/contacts`, { onSuccess: onClose })}
            submitLabel="Add"
            submitting={form.processing}
        >
            {tabs}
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
                        (latest.total ? ` of ${plural(latest.total, 'row')}` : '') +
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
