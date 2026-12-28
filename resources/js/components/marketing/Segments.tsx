import { router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';

import FilterEditor, { blank, FilterCount, starters, useFilterPreview } from '@/components/marketing/FilterEditor';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import Info from '@/components/ui/Info';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import { Counted } from '@/components/ui/primitives';
import { number } from '@/lib/format';
import type { AudienceFilter, FilterOptions, Segment } from '@/types';

export default function SegmentsCard({
    path,
    listId,
    segments,
    options,
}: {
    path: string;
    listId: string;
    segments: Segment[];
    options: FilterOptions;
}) {
    const { errors } = usePage().props;
    const [editing, setEditing] = useState<Segment | 'new' | null>(null);

    return (
        <Card
            title={
                <>
                    <Counted count={segments.length} tone="neutral">
                        Segments
                    </Counted>
                    <Info label="segments">
                        <span>
                            Part of this list, like people who clicked lately. Who’s in it stays up to date, and a
                            campaign can go to it instead of everyone.
                        </span>
                    </Info>
                </>
            }
            actions={
                <Button variant="secondary" onClick={() => setEditing('new')}>
                    New segment
                </Button>
            }
            flush
        >
            {errors.segment && (
                <Notice tone="bad" className="m-3">
                    {errors.segment}
                </Notice>
            )}
            {segments.length > 0 && (
                <table className="data-table">
                    <tbody>
                        {segments.map((segment) => (
                            <tr key={segment.id}>
                                <td>
                                    <button
                                        type="button"
                                        className="cursor-pointer border-0 bg-transparent p-0 font-semibold hover:underline"
                                        onClick={() => setEditing(segment)}
                                    >
                                        {segment.name}
                                    </button>
                                </td>
                                <td className="text-right text-ink-muted tabular-nums">
                                    {segment.count !== null && `${number(segment.count)} people`}
                                </td>
                                <td className="w-0">
                                    <Menu
                                        label={`More for ${segment.name}`}
                                        items={[
                                            { label: 'Edit', onSelect: () => setEditing(segment) },
                                            {
                                                label: 'Delete',
                                                danger: true,
                                                onSelect: () =>
                                                    router.delete(`${path}/segments/${segment.id}`, {
                                                        preserveScroll: true,
                                                    }),
                                            },
                                        ]}
                                    />
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}
            {editing && (
                <SegmentDrawer
                    key={editing === 'new' ? 'new' : editing.id}
                    path={path}
                    listId={listId}
                    segment={editing === 'new' ? null : editing}
                    options={options}
                    onClose={() => setEditing(null)}
                />
            )}
        </Card>
    );
}

function SegmentDrawer({
    path,
    listId,
    segment,
    options,
    onClose,
}: {
    path: string;
    listId: string;
    segment: Segment | null;
    options: FilterOptions;
    onClose: () => void;
}) {
    const form = useForm<{ name: string; filter: AudienceFilter }>({
        name: segment?.name ?? '',
        filter: segment?.filter ?? blank,
    });
    const [started, setStarted] = useState(segment !== null);
    const counted = useFilterPreview(started ? listId : '', form.data.filter);
    const start = (name: string, filter: AudienceFilter) => {
        form.setData({ name, filter });
        setStarted(true);
    };
    const save = () => {
        const options = { preserveScroll: true, onSuccess: onClose };
        if (segment) {
            form.put(`${path}/segments/${segment.id}`, options);
        } else {
            form.post(`${path}/segments`, options);
        }
    };

    return (
        <FormDrawer
            title={segment ? 'Edit segment' : 'New segment'}
            onClose={onClose}
            onSubmit={save}
            submitLabel="Save segment"
            submitting={form.processing}
            disabled={!started || counted.problem !== null}
            footerTop={started && <FilterCount {...counted} />}
        >
            {!started ? (
                <div className="flex flex-col gap-2">
                    {[...starters, { name: 'Start from scratch', filter: blank }].map(({ name, filter }) => (
                        <button
                            key={name}
                            type="button"
                            onClick={() => start(filter === blank ? '' : name, filter)}
                            className="cursor-pointer rounded-control border border-line bg-surface px-3.5 py-2.5 text-left text-ui font-semibold hover:bg-fill"
                        >
                            {name}
                        </button>
                    ))}
                </div>
            ) : (
                <>
                    <Field
                        label="Name"
                        value={form.data.name}
                        maxLength={120}
                        onChange={(event) => form.setData('name', event.target.value)}
                        error={form.errors.name}
                    />
                    <FilterEditor
                        filter={form.data.filter}
                        options={options}
                        onChange={(filter) => form.setData('filter', filter)}
                    />
                    {counted.preview && counted.preview.sample.length > 0 && (
                        <div className="rounded-control border border-line bg-surface text-ui">
                            {counted.preview.sample.slice(0, 8).map((person) => (
                                <div
                                    key={person.id}
                                    className="truncate border-b border-divider px-3 py-1.5 last:border-b-0"
                                >
                                    {person.email}
                                    {person.name && <span className="ml-1.5 text-ink-muted">{person.name}</span>}
                                </div>
                            ))}
                        </div>
                    )}
                </>
            )}
        </FormDrawer>
    );
}
