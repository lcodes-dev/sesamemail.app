import { useForm } from '@inertiajs/react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import PublicLayout from '@/layouts/PublicLayout';

interface Choice {
    id: string;
    name: string;
    description: string | null;
    subscribed: boolean;
}

export default function Preferences({ email, lists }: { email: string; lists: Choice[] }) {
    const form = useForm({ lists: Object.fromEntries(lists.map((list) => [list.id, list.subscribed])) });

    return (
        <PublicLayout title="Your email preferences">
            <Card
                title={`Emails for ${email}`}
                footer={
                    <>
                        {form.recentlySuccessful && <span className="self-center text-[13px] text-ok">Saved</span>}
                        <Button
                            onClick={() => form.put(window.location.href, { preserveScroll: true })}
                            disabled={form.processing || !form.isDirty}
                        >
                            Save
                        </Button>
                    </>
                }
            >
                <div className="flex flex-col gap-3">
                    {lists.map((list) => (
                        <label key={list.id} className="flex items-start gap-2.5 text-[13.5px]">
                            <input
                                type="checkbox"
                                className="mt-1"
                                checked={form.data.lists[list.id]}
                                onChange={(event) =>
                                    form.setData('lists', { ...form.data.lists, [list.id]: event.target.checked })
                                }
                            />
                            <span>
                                <b className="block font-semibold">{list.name}</b>
                                {list.description && (
                                    <span className="text-[12.5px] text-ink-muted">{list.description}</span>
                                )}
                            </span>
                        </label>
                    ))}
                    {lists.length === 0 && <p className="m-0 text-ink-muted">You’re not on any lists.</p>}
                </div>
            </Card>
        </PublicLayout>
    );
}
