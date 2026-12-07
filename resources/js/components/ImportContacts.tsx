import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import { Choice } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import { number } from '@/lib/format';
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

export default function ImportContacts({ lists, onClose }: { lists: ContactList[]; onClose: () => void }) {
    const { base } = useWorkspace();
    const [listId, setListId] = useState(lists[0].id);
    const list = lists.find((list) => list.id === listId) ?? lists[0];
    const form = useForm<{ file: File | null; attested: boolean | null }>({ file: null, attested: null });
    const [counts, setCounts] = useState<ReturnType<typeof preview> | null>(null);
    const choose = async (file: File | undefined) => {
        form.setData('file', file ?? null);
        setCounts(file ? preview(await file.text()) : null);
    };
    const submit = () =>
        form.post(`${base}/contact-lists/${list.id}/contact-imports`, { forceFormData: true, onSuccess: onClose });

    return (
        <Drawer
            title="Import contacts"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button
                        onClick={submit}
                        disabled={form.processing || !counts?.ready || form.data.attested === null}
                    >
                        Import {counts ? number(counts.ready) : ''}
                    </Button>
                </>
            }
        >
            <div className="flex flex-col gap-3.5">
                {lists.length > 1 && (
                    <label className="flex flex-col gap-1.5 text-[13.5px]">
                        <b className="font-semibold">Into list</b>
                        <select
                            value={listId}
                            onChange={(event) => setListId(event.target.value)}
                            className="h-10 rounded-lg border border-line bg-surface px-2.5 text-[13.5px] outline-none focus:border-primary"
                        >
                            {lists.map((list) => (
                                <option key={list.id} value={list.id}>
                                    {list.name}
                                </option>
                            ))}
                        </select>
                    </label>
                )}
                <label className="flex flex-col gap-1.5 text-[13.5px]">
                    <b className="font-semibold">CSV file</b>
                    <input type="file" accept=".csv,text/csv" onChange={(event) => choose(event.target.files?.[0])} />
                    <span className="text-[12.5px] text-ink-muted">
                        Needs an email column. name, first_name and last_name fill the name; other columns become
                        attributes.
                    </span>
                    {form.errors.file && <span className="text-[12.5px] text-bad">{form.errors.file}</span>}
                </label>

                {counts && (
                    <p className="m-0 text-[13.5px]">
                        {counts.hasEmail
                            ? `${number(counts.rows)} rows · ${number(counts.ready)} ready · ${number(counts.invalid)} invalid. Suppressed addresses are skipped on import.`
                            : 'This file has no email column.'}
                    </p>
                )}

                <div className="flex flex-col gap-2">
                    <b className="text-[13.5px] font-semibold">Did they agree to hear from you?</b>
                    <Choice
                        selected={form.data.attested === true}
                        onSelect={() => form.setData('attested', true)}
                        title="Yes, I have their consent"
                        detail="They join straight away. Sesame records that you vouched for it."
                    />
                    <Choice
                        selected={form.data.attested === false}
                        onSelect={() => form.setData('attested', false)}
                        title="Not sure, ask them"
                        detail={
                            list.double_opt_in
                                ? `Each one gets a confirmation email from ${list.from_address}.`
                                : "This list doesn't ask for confirmation, so they join straight away."
                        }
                    />
                </div>
            </div>
        </Drawer>
    );
}
