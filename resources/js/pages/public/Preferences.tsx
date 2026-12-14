import { useForm } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { CheckboxField } from '@/components/ui/Field';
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
                        {form.recentlySuccessful && <span className="self-center text-ui text-ok">Saved</span>}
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
                        <CheckboxField
                            key={list.id}
                            label={list.name}
                            description={list.description}
                            checked={form.data.lists[list.id]}
                            onChange={(event) =>
                                form.setData('lists', { ...form.data.lists, [list.id]: event.target.checked })
                            }
                        />
                    ))}
                    {lists.length === 0 && <p className="m-0 text-ink-muted">You’re not on any lists.</p>}
                </div>
            </Card>
        </PublicLayout>
    );
}
