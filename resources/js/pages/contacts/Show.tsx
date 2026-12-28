import { Link, router } from '@inertiajs/react';

import { Moment } from '@/components/automations/People';
import Card from '@/components/ui/Card';
import Icon from '@/components/ui/Icon';
import KeyValueList from '@/components/ui/KeyValueList';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { Contact, ContactList, MemberStatus } from '@/types';

interface Entry {
    at: string;
    kind: string;
    title: string | null;
    detail: string | null;
    link_id: string | null;
}

interface Props {
    contact: Contact & {
        attributes: Record<string, unknown>;
        lists: (ContactList & { join: { status: MemberStatus } })[];
    };
    timeline: Entry[];
}

const page = 50;

const what: Record<string, string> = {
    'email.send': 'Email sent',
    'email.open': 'Opened an email',
    'email.click': 'Clicked in an email',
    'email.bounce': 'Email bounced',
    'email.complaint': 'Marked an email as spam',
    joined: 'Joined',
    left: 'Left',
    conversation: 'Wrote to you',
    automation: 'Started an automation',
};

const how: Record<string, string> = {
    form: 'With the sign-up form or their preferences',
    api: 'Through the API',
    import_attested: 'In an import',
    confirmed: 'Confirmed by email',
    unsubscribed: '',
    admin: 'Added by your team',
};

export default function Show({ contact, timeline }: Props) {
    const { base } = useWorkspace();
    const older = useQuery().has('before');
    const path = `${base}/contacts/${contact.id}`;
    const attributes = Object.entries(contact.attributes ?? {});

    return (
        <AppLayout title={contact.email} parent={{ label: 'Audience', href: `${base}/contact-lists` }}>
            <PageHeader
                title={contact.email}
                badge={contact.status !== 'active' && <Pill status={contact.status}>{label(contact.status)}</Pill>}
                description={contact.name}
            />

            <div className="flex flex-col gap-3">
                <Card flush>
                    <KeyValueList
                        divided
                        items={[
                            {
                                label: 'Lists',
                                value:
                                    contact.lists.length > 0 ? (
                                        <span className="flex flex-wrap gap-x-3 gap-y-1">
                                            {contact.lists.map((list) => (
                                                <span key={list.id} className="inline-flex items-center gap-1.5">
                                                    <Link href={`${base}/contact-lists/${list.id}`}>{list.name}</Link>
                                                    {list.join.status !== 'subscribed' && (
                                                        <Pill status={list.join.status}>
                                                            {list.join.status === 'pending'
                                                                ? 'Confirming'
                                                                : 'Unsubscribed'}
                                                        </Pill>
                                                    )}
                                                    <button
                                                        type="button"
                                                        aria-label={`Take off ${list.name}`}
                                                        title={`Take off ${list.name}`}
                                                        className="grid size-5 cursor-pointer place-items-center rounded-md border-0 bg-transparent text-ink-muted hover:bg-fill hover:text-ink"
                                                        onClick={() =>
                                                            router.delete(
                                                                `${base}/contact-lists/${list.id}/contacts/${contact.id}`,
                                                            )
                                                        }
                                                    >
                                                        <Icon name="close" className="size-3" />
                                                    </button>
                                                </span>
                                            ))}
                                        </span>
                                    ) : (
                                        'None'
                                    ),
                            },
                            ...attributes.map(([name, value]) => ({
                                label: name,
                                value: typeof value === 'string' ? value : JSON.stringify(value),
                            })),
                            { label: 'Added', value: dateTime(contact.created_at) },
                        ]}
                    />
                </Card>
                <Card title="What happened">
                    {older && (
                        <p className="mt-0 mb-3 text-ui">
                            <Link href={path}>Back to the newest</Link>
                        </p>
                    )}
                    <ol className="m-0 flex list-none flex-col gap-3 p-0 text-ui">
                        {timeline.map((entry, index) => (
                            // Two things can happen at the same moment, and nothing else tells them apart.
                            // eslint-disable-next-line react/no-array-index-key
                            <Moment key={index} at={entry.at} title={titleOf(entry)} detail={detailOf(entry, base)} />
                        ))}
                    </ol>
                    {timeline.length === 0 && <p className="m-0 text-ink-muted">Nothing yet.</p>}
                    {timeline.length === page && (
                        <p className="mt-3 mb-0 text-ui">
                            <Link href={path} data={{ before: timeline[page - 1].at }}>
                                See older
                            </Link>
                        </p>
                    )}
                </Card>
            </div>
        </AppLayout>
    );
}

function titleOf({ kind, title }: Entry) {
    if (kind === 'event') {
        return <span className="font-mono text-xs">{title}</span>;
    }
    if (kind === 'joined' || kind === 'left') {
        return `${what[kind]} ${title ?? 'a list'}`;
    }

    return what[kind] ?? label(kind);
}

function detailOf({ kind, title, detail, link_id }: Entry, base: string) {
    if (kind === 'event') {
        return detail && <span className="font-mono text-xs">{detail}</span>;
    }
    if (kind === 'joined' || kind === 'left') {
        return detail && how[detail];
    }
    if (kind === 'conversation') {
        return link_id && <Link href={`${base}/conversations/${link_id}`}>{title}</Link>;
    }
    if (kind === 'automation') {
        return <Link href={`${base}/automations/${link_id}`}>{title}</Link>;
    }

    return [title, detail].filter(Boolean).join(': ');
}
