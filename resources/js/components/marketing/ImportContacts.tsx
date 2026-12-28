import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { FormDrawer } from '@/components/ui/Drawer';
import { CheckboxField, SelectField } from '@/components/ui/Field';
import RadioCards from '@/components/ui/RadioCards';
import { number, plural } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { ContactList } from '@/types';

/** A quick read of the file before upload; the server's own count is the one that sticks. */
function preview(text: string) {
    const lines = text
        .replace(/^\uFEFF/, '')
        .split(/\r?\n/)
        .filter((line) => line.trim());
    const header = (lines[0] ?? '').split(',').map((column) => column.trim().replace(/^"|"$/g, '').toLowerCase());
    const at = header.indexOf('email');
    const rows = lines.slice(1);
    const ready =
        at < 0
            ? 0
            : rows.filter((row) =>
                  /^[^\s@,;<>()]+@[^\s@,;<>()]+\.[^\s@,;<>()]+$/.test(
                      (row.split(',')[at] ?? '').trim().replace(/^"|"$/g, ''),
                  ),
              ).length;

    return { hasEmail: at >= 0, rows: rows.length, ready, invalid: rows.length - ready };
}

export default function ImportContacts({
    lists,
    title = 'Import contacts',
    tabs,
    onClose,
}: {
    lists: ContactList[];
    title?: string;
    /** Other ways to add people, shown on top. */
    tabs?: React.ReactNode;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const [listId, setListId] = useState(lists[0].id);
    const list = lists.find((list) => list.id === listId) ?? lists[0];
    const form = useForm<{ file: File | null; attested: boolean | null; check: boolean }>({
        file: null,
        attested: null,
        check: true,
    });
    const [counts, setCounts] = useState<ReturnType<typeof preview> | null>(null);
    const choose = async (file: File | undefined) => {
        form.setData('file', file ?? null);
        setCounts(file ? preview(await file.text()) : null);
    };
    const submit = () =>
        form.post(`${base}/contact-lists/${list.id}/contact-imports`, { forceFormData: true, onSuccess: onClose });

    return (
        <FormDrawer
            title={title}
            onClose={onClose}
            onSubmit={submit}
            submitLabel={`Import ${counts ? number(counts.ready) : ''}`}
            submitting={form.processing}
            disabled={!counts?.ready || form.data.attested === null}
        >
            {tabs}
            {lists.length > 1 && (
                <SelectField label="Into list" value={listId} onChange={(event) => setListId(event.target.value)}>
                    {lists.map((list) => (
                        <option key={list.id} value={list.id}>
                            {list.name}
                        </option>
                    ))}
                </SelectField>
            )}
            <label className="flex flex-col gap-1.5 text-ui">
                <b className="font-semibold">CSV file</b>
                <input type="file" accept=".csv,text/csv" onChange={(event) => void choose(event.target.files?.[0])} />
                <span className="text-ui text-ink-muted">
                    Needs an email column. name, first_name and last_name fill the name; other columns become
                    attributes.
                </span>
                {form.errors.file && <span className="text-ui text-bad">{form.errors.file}</span>}
            </label>

            {counts && (
                <p className="m-0 text-ui">
                    {counts.hasEmail
                        ? `${plural(counts.rows, 'row')} · ${number(counts.ready)} ready · ${number(counts.invalid)} invalid. Suppressed addresses are skipped on import.`
                        : 'This file has no email column.'}
                </p>
            )}

            <CheckboxField
                label="Leave out mistyped, temporary and unreachable addresses"
                checked={form.data.check}
                onChange={(event) => form.setData('check', event.target.checked)}
            />

            <div className="flex flex-col gap-2">
                <b className="text-ui font-semibold">Did they agree to hear from you?</b>
                <RadioCards
                    name="attested"
                    value={form.data.attested === null ? null : form.data.attested ? 'yes' : 'no'}
                    onChange={(choice) => form.setData('attested', choice === 'yes')}
                    options={[
                        {
                            value: 'yes',
                            title: 'Yes, I have their consent',
                            description: 'They join straight away. Sesame records that you vouched for it.',
                        },
                        {
                            value: 'no',
                            title: 'Not sure, ask them',
                            description: list.double_opt_in
                                ? `Each one gets a confirmation email from ${list.from_address}.`
                                : "This list doesn't ask for confirmation, so they join straight away.",
                        },
                    ]}
                />
            </div>
        </FormDrawer>
    );
}
