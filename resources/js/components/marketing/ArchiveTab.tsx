import { router, usePage } from '@inertiajs/react';

import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import { CheckboxField } from '@/components/ui/Field';
import Switch from '@/components/ui/Switch';
import type { ContactList } from '@/types';

/** The list's public page of past campaigns. */
export default function ArchiveTab({ list, path }: { list: ContactList; path: string }) {
    const { public_url } = usePage().props;
    const save = (changes: { enabled?: boolean; indexable?: boolean }) =>
        router.put(
            `${path}/archive`,
            { enabled: list.archive_enabled, indexable: list.archive_indexable, ...changes },
            { preserveScroll: true },
        );

    return (
        <Card>
            <div className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center gap-3">
                    <Switch label="Archive" checked={list.archive_enabled} onChange={(enabled) => save({ enabled })} />
                    <b className="font-semibold">Archive is {list.archive_enabled ? 'live' : 'off'}</b>
                    {list.archive_enabled && (
                        <span className="ml-auto max-w-full min-w-0">
                            <CopyField value={`${public_url}/a/${list.archive_slug}`} />
                        </span>
                    )}
                </div>
                <p className="m-0 text-ui text-ink-muted">
                    A public page of the campaigns you publish, without names or unsubscribe links. It has an RSS feed.
                </p>
                {list.archive_enabled && (
                    <CheckboxField
                        label="Show it in search engines"
                        checked={list.archive_indexable}
                        onChange={(event) => save({ indexable: event.target.checked })}
                    />
                )}
            </div>
        </Card>
    );
}
