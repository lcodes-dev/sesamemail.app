import { router, useForm, usePage } from '@inertiajs/react';

import BlogNewsletter from '@/components/marketing/BlogNewsletter';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import CopyField from '@/components/ui/CopyField';
import Field, { CheckboxField, TextareaField } from '@/components/ui/Field';
import SettingRow from '@/components/ui/SettingRow';
import { useToast } from '@/components/ui/Toast';
import type { ContactList, Feed, Segment, SenderOption, SignupForm } from '@/types';

const mostFields = 5;

interface Props {
    list: ContactList;
    form: SignupForm | null;
    path: string;
}

/** How the list grows and gets its issues: a sign-up form, an archive, and a blog that fills it. */
export default function PublishingCard({
    list,
    form,
    path,
    feed,
    senders,
    segments,
}: Props & { feed: Feed | null; senders: SenderOption[]; segments: Segment[] }) {
    return (
        <Card title="Publishing" flush>
            <SettingRow
                label="Sign-up form"
                value={form?.enabled ? 'On' : 'Off'}
                info={
                    <span>
                        A page where people join this list. You can also put the form on your own site. Mistyped and
                        throwaway addresses are turned away.
                    </span>
                }
            >
                <FormEditor list={list} form={form} path={path} />
            </SettingRow>
            <SettingRow
                label="Archive"
                value={list.archive_enabled ? 'On' : 'Off'}
                info={
                    <span>
                        A page with the campaigns you choose to publish. Names and unsubscribe links are taken out. It
                        has an RSS feed too.
                    </span>
                }
            >
                <ArchiveEditor list={list} path={path} />
            </SettingRow>
            <BlogNewsletter feed={feed} path={path} senders={senders} segments={segments} />
        </Card>
    );
}

function FormEditor({ list, form: saved, path }: Props) {
    const settings = saved?.settings;
    const form = useForm({
        enabled: saved?.enabled ?? true,
        title: settings?.title ?? list.name,
        description: settings?.description ?? list.description ?? '',
        ask_name: settings?.ask_name ?? false,
        fields: settings?.fields ?? [],
        consent: settings?.consent ?? `By subscribing you agree to get ${list.name} by email. You can leave any time.`,
        success: settings?.success ?? 'You’re on the list.',
        allowed_origins: (saved?.allowed_origins ?? []).join('\n'),
    });
    const errors: Partial<Record<string, string>> = form.errors;
    const siteError = Object.entries(errors).find(([field]) => field.startsWith('allowed_origins'))?.[1];
    const { fields } = form.data;
    const save = () => {
        form.transform((data) => ({
            ...data,
            fields: data.fields.filter((field) => field.label.trim() !== ''),
            allowed_origins: data.allowed_origins
                .split('\n')
                .map((site) => site.trim())
                .filter(Boolean),
        }));
        form.put(`${path}/signup-form`, { preserveScroll: true });
    };

    return (
        <>
            {saved?.enabled && <Addresses form={saved} />}
            <CheckboxField
                label="People can sign up"
                checked={form.data.enabled}
                onChange={(event) => form.setData('enabled', event.target.checked)}
            />
            <Field
                label="Title"
                value={form.data.title}
                onChange={(event) => form.setData('title', event.target.value)}
                error={errors.title}
            />
            <TextareaField
                label="Description"
                rows={2}
                value={form.data.description}
                onChange={(event) => form.setData('description', event.target.value)}
                error={errors.description}
            />
            <CheckboxField
                label="Ask for a name"
                checked={form.data.ask_name}
                onChange={(event) => form.setData('ask_name', event.target.checked)}
            />
            {fields.map((field, index) => (
                <div key={index} className="flex items-end gap-2">
                    <div className="flex-1">
                        <Field
                            label={`Question ${index + 1}`}
                            placeholder="Company"
                            value={field.label}
                            onChange={(event) =>
                                form.setData('fields', fields.with(index, { ...field, label: event.target.value }))
                            }
                        />
                    </div>
                    <Button variant="secondary" onClick={() => form.setData('fields', fields.toSpliced(index, 1))}>
                        Remove
                    </Button>
                </div>
            ))}
            {errors.fields && <span className="text-xs text-bad">{errors.fields}</span>}
            {fields.length < mostFields && (
                <div>
                    <Button
                        variant="secondary"
                        onClick={() => form.setData('fields', [...fields, { key: '', label: '' }])}
                    >
                        Add a question
                    </Button>
                </div>
            )}
            <TextareaField
                label="What people agree to"
                rows={2}
                value={form.data.consent}
                onChange={(event) => form.setData('consent', event.target.value)}
                error={errors.consent}
            />
            {!list.double_opt_in && (
                <Field
                    label="After signing up"
                    value={form.data.success}
                    onChange={(event) => form.setData('success', event.target.value)}
                    error={errors.success}
                />
            )}
            <TextareaField
                label="Sites that can send sign-ups with JavaScript"
                rows={2}
                placeholder="https://acme.io"
                hint="One a line. The HTML form works without this."
                value={form.data.allowed_origins}
                onChange={(event) => form.setData('allowed_origins', event.target.value)}
                error={siteError}
            />
            <div>
                <Button onClick={save} disabled={form.processing}>
                    Save
                </Button>
            </div>
        </>
    );
}

function Addresses({ form }: { form: SignupForm }) {
    const toast = useToast();
    const { public_url } = usePage().props;
    const url = `${public_url}/f/${form.id}`;
    const copy = async () => {
        await navigator.clipboard.writeText(embedCode(form, url));
        toast('Copied to clipboard');
    };

    return (
        <div className="flex items-center gap-2">
            <div className="min-w-0 flex-1">
                <CopyField value={url} />
            </div>
            <Button variant="secondary" onClick={() => void copy()}>
                Copy HTML
            </Button>
        </div>
    );
}

const escaped = (text: string) =>
    text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');

function embedCode({ settings }: SignupForm, url: string) {
    return [
        `<form action="${url}" method="post">`,
        '  <label>Email <input type="email" name="email" required></label>',
        ...(settings.ask_name ? ['  <label>Name <input type="text" name="name"></label>'] : []),
        ...settings.fields.map(
            ({ key, label }) => `  <label>${escaped(label)} <input type="text" name="fields[${key}]"></label>`,
        ),
        '  <input type="text" name="website" tabindex="-1" autocomplete="off" aria-hidden="true" style="display:none">',
        '  <button type="submit">Subscribe</button>',
        ...(settings.consent ? [`  <p>${escaped(settings.consent)}</p>`] : []),
        '</form>',
    ].join('\n');
}

function ArchiveEditor({ list, path }: { list: ContactList; path: string }) {
    const { public_url } = usePage().props;
    const save = (changes: { enabled?: boolean; indexable?: boolean }) =>
        router.put(
            `${path}/archive`,
            { enabled: list.archive_enabled, indexable: list.archive_indexable, ...changes },
            { preserveScroll: true },
        );

    return (
        <>
            {list.archive_enabled && <CopyField value={`${public_url}/a/${list.archive_slug}`} />}
            <CheckboxField
                label="Anyone can read published campaigns"
                checked={list.archive_enabled}
                onChange={(event) => save({ enabled: event.target.checked })}
            />
            {list.archive_enabled && (
                <CheckboxField
                    label="Show it in search engines"
                    checked={list.archive_indexable}
                    onChange={(event) => save({ indexable: event.target.checked })}
                />
            )}
        </>
    );
}
