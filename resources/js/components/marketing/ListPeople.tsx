import { Link, router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import SegmentDrawer from '@/components/marketing/SegmentDrawer';
import Card from '@/components/ui/Card';
import LoadMore from '@/components/ui/LoadMore';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import Pill from '@/components/ui/Pill';
import { day, number } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { Contact, ContactList, FilterOptions, MemberCounts, MemberStatus, Segment } from '@/types';

export type Member = Contact & { join: { status: MemberStatus; subscribed_at: string | null; created_at: string } };

const statusLabels: Record<MemberStatus, string> = {
    subscribed: 'Subscribed',
    pending: 'Confirming',
    unsubscribed: 'Unsubscribed',
};

interface Props {
    list: ContactList;
    path: string;
    members: Member[];
    counts: MemberCounts | null;
    segments: Segment[];
    options: FilterOptions;
    onAdd: () => void;
    onForm: () => void;
}

export default function ListPeople({ list, path, members, counts, segments, options, onAdd, onForm }: Props) {
    const { base } = useWorkspace();
    const { errors } = usePage().props;
    const query = useQuery();
    const [editing, setEditing] = useState<Segment | 'new' | null>(null);
    const status = query.get('status');
    const search = query.get('q');
    const segment = segments.find(({ id }) => id === query.get('segment'));
    const everyone = counts ? counts.subscribed + counts.pending : 0;
    const empty = !counts || everyone + counts.unsubscribed === 0;

    if (empty) {
        return (
            <Card>
                <div className="flex flex-col items-center gap-3 py-8 text-center">
                    <b className="font-display text-lg font-bold">Nobody here yet</b>
                    <span className="flex flex-wrap justify-center gap-x-1.5 text-ink-muted">
                        <button type="button" className={textLink} onClick={onAdd}>
                            Add people
                        </button>
                        yourself, or
                        <button type="button" className={textLink} onClick={onForm}>
                            share a sign-up form
                        </button>
                    </span>
                </div>
            </Card>
        );
    }

    return (
        <div className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-1.5">
                <Chip path={path} on={!status && !segment} count={everyone}>
                    Everyone
                </Chip>
                <Chip
                    path={path}
                    filter={{ status: 'subscribed' }}
                    on={status === 'subscribed'}
                    count={counts.subscribed}
                >
                    Subscribed
                </Chip>
                {(counts.pending > 0 || status === 'pending') && (
                    <Chip path={path} filter={{ status: 'pending' }} on={status === 'pending'} count={counts.pending}>
                        Confirming
                    </Chip>
                )}
                {(counts.unsubscribed > 0 || status === 'unsubscribed') && (
                    <Chip
                        path={path}
                        filter={{ status: 'unsubscribed' }}
                        on={status === 'unsubscribed'}
                        count={counts.unsubscribed}
                    >
                        Unsubscribed
                    </Chip>
                )}
                <span aria-hidden className="mx-1.5 h-5 w-px bg-line" />
                {segments.map((one) => (
                    <Chip key={one.id} path={path} filter={{ segment: one.id }} on={one === segment} count={one.count}>
                        {one.name}
                    </Chip>
                ))}
                {segment && (
                    <Menu
                        label={`More for ${segment.name}`}
                        items={[
                            { label: 'Edit segment', onSelect: () => setEditing(segment) },
                            {
                                label: 'Delete segment',
                                danger: true,
                                onSelect: () =>
                                    router.delete(`${path}/segments/${segment.id}`, { preserveScroll: true }),
                            },
                        ]}
                    />
                )}
                <button
                    type="button"
                    onClick={() => setEditing('new')}
                    className="h-8 cursor-pointer rounded-full border border-dashed border-field bg-transparent px-3 text-ui font-semibold text-ink-muted hover:bg-fill hover:text-ink"
                >
                    + New segment
                </button>
            </div>
            {errors.segment && <Notice tone="bad">{errors.segment}</Notice>}

            <Card flush>
                <LoadMore key={query.toString().replace(/&?page=\d+/, '')} data="members">
                    <table className="data-table table-fixed">
                        <thead>
                            <tr>
                                <th className="w-[38%] max-sm:w-auto">Email</th>
                                <th className="w-[28%] max-sm:hidden">Name</th>
                                <th className="max-sm:w-[116px]">Status</th>
                                <th className="w-24 text-right max-sm:hidden">Joined</th>
                            </tr>
                        </thead>
                        <tbody>
                            {members.map((member) => {
                                const href = `${base}/contacts/${member.id}`;

                                return (
                                    <tr
                                        key={member.id}
                                        className="cursor-pointer hover:bg-fill"
                                        onClick={() => router.visit(href)}
                                    >
                                        <td className="truncate">
                                            <Link
                                                href={href}
                                                className="font-semibold text-ink"
                                                onClick={(event) => event.stopPropagation()}
                                            >
                                                {member.email}
                                            </Link>
                                        </td>
                                        <td className="truncate max-sm:hidden">{member.name}</td>
                                        <td>
                                            {member.status !== 'active' ? (
                                                <Pill status={member.status}>{label(member.status)}</Pill>
                                            ) : (
                                                <Pill tone={member.join.status === 'pending' ? 'warn' : 'neutral'}>
                                                    {statusLabels[member.join.status]}
                                                </Pill>
                                            )}
                                        </td>
                                        <td className="text-right whitespace-nowrap text-ink-muted tabular-nums max-sm:hidden">
                                            {day(member.join.subscribed_at ?? member.join.created_at)}
                                        </td>
                                    </tr>
                                );
                            })}
                        </tbody>
                    </table>
                </LoadMore>
                {members.length === 0 && (
                    <p className="m-0 px-3.5 py-4 text-ink-muted">
                        {search ? `Nobody matches “${search}”.` : 'Nobody here right now.'}
                    </p>
                )}
            </Card>

            {editing && (
                <SegmentDrawer
                    key={editing === 'new' ? 'new' : editing.id}
                    path={path}
                    listId={list.id}
                    segment={editing === 'new' ? null : editing}
                    options={options}
                    onClose={() => setEditing(null)}
                />
            )}
        </div>
    );
}

const textLink = 'cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline';

function Chip({
    path,
    filter = {},
    on,
    count,
    children,
}: {
    path: string;
    filter?: { status?: MemberStatus; segment?: string };
    on: boolean;
    count: number | null;
    children: React.ReactNode;
}) {
    return (
        <Link
            href={path}
            data={filter}
            preserveScroll
            preserveState
            aria-current={on ? 'true' : undefined}
            className={`inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-ui font-semibold no-underline hover:no-underline ${on ? 'border-transparent bg-fill text-ink' : 'border-line text-ink-muted hover:text-ink'}`}
        >
            {children}
            {count !== null && <span className="font-normal tabular-nums">{number(count)}</span>}
        </Link>
    );
}
