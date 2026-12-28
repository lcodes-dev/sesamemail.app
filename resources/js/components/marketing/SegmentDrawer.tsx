import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import FilterEditor, { blank, FilterCount, starters, useFilterPreview } from '@/components/marketing/FilterEditor';
import { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import type { AudienceFilter, FilterOptions, Segment } from '@/types';

/** Makes or changes a saved part of a list. */
export default function SegmentDrawer({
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
