import { router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import { useStart } from '@/components/automations/Recipes';
import Button, { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Field, { TextareaField } from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import Pill from '@/components/ui/Pill';
import SettingRow, { SettingRows } from '@/components/ui/SettingRow';
import Switch from '@/components/ui/Switch';
import { useToast } from '@/components/ui/Toast';
import { useWorkspace } from '@/lib/hooks';
import type { Automation, ContactList, SignupForm, SignupSettings } from '@/types';

const mostFields = 5;

interface Props {
    list: ContactList;
    form: SignupForm | null;
    path: string;
    /** The automation that greets people who join, if there is one. */
    welcome: Pick<Automation, 'id' | 'name' | 'status'> | null;
}

/** The form people join the list with, written on a preview of it. Every change is kept as it's made. */
export default function SignupFormTab({ list, form: saved, path, welcome }: Props) {
    const errors: Partial<Record<string, string>> = usePage().props.errors;
    const [settings, setSettings] = useState<SignupSettings>(
        saved?.settings ?? {
            title: list.name,
            description: list.description ?? '',
            ask_name: false,
            fields: [],
            consent: `By subscribing you agree to get ${list.name} by email. You can leave any time.`,
            success: 'You’re on the list.',
        },
    );
    const [sites, setSites] = useState((saved?.allowed_origins ?? []).join('\n'));
    const enabled = saved?.enabled ?? false;
    const save = (changes: Partial<SignupSettings> = {}, live = enabled) => {
        const next = { ...settings, ...changes };
        setSettings(next);
        router.put(
            `${path}/signup-form`,
            {
                ...next,
                fields: next.fields.filter((field) => field.label.trim() !== ''),
                enabled: live,
                allowed_origins: sites
                    .split('\n')
                    .map((site) => site.trim())
                    .filter(Boolean),
            } as unknown as Record<string, string>,
            { preserveScroll: true },
        );
    };
    const kept = () => {
        const before = { settings: saved?.settings, sites: (saved?.allowed_origins ?? []).join('\n') };
        if (JSON.stringify(before) !== JSON.stringify({ settings, sites })) {
            save();
        }
    };
    const edit = (changes: Partial<SignupSettings>) => setSettings({ ...settings, ...changes });
    const siteError = Object.entries(errors).find(([field]) => field.startsWith('allowed_origins'))?.[1];

    return (
        <div className="flex flex-col gap-3">
            <Card>
                <div className="flex flex-wrap items-center gap-3">
                    <Switch
                        label="Sign-up form"
                        checked={enabled}
                        onChange={(live) => save({ title: settings.title || list.name }, live)}
                    />
                    <b className="font-semibold">Sign-up form is {enabled ? 'live' : 'off'}</b>
                    {enabled && saved && <Address form={saved} />}
                </div>
            </Card>

            <Preview
                settings={settings}
                errors={errors}
                onEdit={edit}
                onKeep={kept}
                onSave={(changes) => save(changes)}
            />

            <SettingRows>
                <SettingRow label="More options" value="Consent text, thank-you message, allowed sites" group>
                    <div className="flex flex-col gap-3 p-3.5" onBlur={kept}>
                        <TextareaField
                            label="What people agree to"
                            rows={2}
                            value={settings.consent}
                            onChange={(event) => edit({ consent: event.target.value })}
                            error={errors.consent}
                        />
                        {!list.double_opt_in && (
                            <Field
                                label="Thank-you message"
                                value={settings.success}
                                onChange={(event) => edit({ success: event.target.value })}
                                error={errors.success}
                            />
                        )}
                        <TextareaField
                            label="Sites that can send sign-ups with JavaScript"
                            rows={2}
                            placeholder="https://acme.io"
                            hint="One a line. The HTML form works without this."
                            value={sites}
                            onChange={(event) => setSites(event.target.value)}
                            error={siteError}
                        />
                        {saved && <CopyHTML form={saved} />}
                    </div>
                </SettingRow>
            </SettingRows>

            {enabled && <Next welcome={welcome} list={list} />}
        </div>
    );
}

function Address({ form }: { form: SignupForm }) {
    const toast = useToast();
    const { public_url } = usePage().props;
    const url = `${public_url}/f/${form.id}`;
    const copy = async () => {
        await navigator.clipboard.writeText(url);
        toast('Copied to clipboard');
    };

    return (
        <span className="ml-auto flex min-w-0 items-center gap-1.5 max-sm:w-full">
            <a
                href={url}
                target="_blank"
                rel="noreferrer"
                className="min-w-0 truncate rounded-md bg-fill px-2 py-1 font-mono text-xs text-ink no-underline max-sm:flex-1"
            >
                {url.replace(/^https?:\/\//, '')}
            </a>
            <Button variant="secondary" size="sm" onClick={() => void copy()}>
                <Icon name="copy" className="size-3.5" />
                Copy
            </Button>
        </span>
    );
}

const bare =
    'field-sizing-content w-full resize-none rounded-lg border border-transparent bg-transparent px-2 py-1 text-[#2b1b1e] outline-none hover:border-[#e6dccf] focus:border-[#c9a24a] focus:bg-white placeholder:text-[#a3948a]';
const box = 'h-10 rounded-lg border border-[#e6dccf] bg-white px-3 text-sm leading-10 text-[#a3948a]';
const addLink =
    'cursor-pointer self-start border-0 bg-transparent p-0 px-2 text-ui font-semibold text-[#6d5c58] hover:text-[#2b1b1e] hover:underline';

/** The form as visitors see it, always in its own light colours, with its words editable where they are. */
function Preview({
    settings,
    errors,
    onEdit,
    onKeep,
    onSave,
}: {
    settings: SignupSettings;
    errors: Partial<Record<string, string>>;
    onEdit: (changes: Partial<SignupSettings>) => void;
    onKeep: () => void;
    onSave: (changes: Partial<SignupSettings>) => void;
}) {
    const { fields } = settings;

    return (
        <div className="flex justify-center rounded-card border border-line bg-[#fffcf8] px-4 py-8 shadow-card">
            <div className="flex w-full max-w-[400px] flex-col gap-3 text-sm text-[#2b1b1e]" onBlur={onKeep}>
                <div className="flex flex-col gap-0.5">
                    <textarea
                        aria-label="Title"
                        rows={1}
                        className={`${bare} font-display text-2xl font-bold`}
                        value={settings.title}
                        onChange={(event) => onEdit({ title: event.target.value.replaceAll('\n', ' ') })}
                    />
                    {errors.title && <span className="px-2 text-xs text-[#d63f2a]">{errors.title}</span>}
                    <textarea
                        aria-label="Description"
                        rows={1}
                        placeholder="Say what people get, and how often"
                        className={`${bare} text-sm`}
                        value={settings.description}
                        onChange={(event) => onEdit({ description: event.target.value })}
                    />
                </div>
                <div className="flex flex-col gap-1 px-2">
                    <span className="text-ui font-semibold">Email</span>
                    <span className={box}>you@example.com</span>
                </div>
                {settings.ask_name && (
                    <Asked label="Name" onRemove={() => onSave({ ask_name: false })}>
                        <span className="text-ui font-semibold">Name</span>
                    </Asked>
                )}
                {fields.map((field, index) => (
                    <Asked
                        // Questions have no identity until they're saved, and are only added at the end.
                        // eslint-disable-next-line react/no-array-index-key
                        key={index}
                        label={field.label || 'the question'}
                        onRemove={() => onSave({ fields: fields.toSpliced(index, 1) })}
                    >
                        <input
                            aria-label={`Question ${index + 1}`}
                            autoFocus={field.key === '' && field.label === ''}
                            placeholder="Company"
                            maxLength={100}
                            className={`${bare} -ml-2 text-ui font-semibold`}
                            value={field.label}
                            onChange={(event) =>
                                onEdit({ fields: fields.with(index, { ...field, label: event.target.value }) })
                            }
                        />
                    </Asked>
                ))}
                {errors.fields && <span className="px-2 text-xs text-[#d63f2a]">{errors.fields}</span>}
                {!settings.ask_name ? (
                    <button type="button" className={addLink} onClick={() => onSave({ ask_name: true })}>
                        + Ask for name
                    </button>
                ) : (
                    fields.length < mostFields && (
                        <button
                            type="button"
                            className={addLink}
                            onClick={() => onEdit({ fields: [...fields, { key: '', label: '' }] })}
                        >
                            + Ask something else
                        </button>
                    )
                )}
                <span
                    aria-hidden
                    className="mx-2 grid h-10 place-items-center rounded-control bg-[#ffd760] text-ui font-semibold text-[#2b1b1e]"
                >
                    Subscribe
                </span>
                {settings.consent && <p className="m-0 px-2 text-xs text-[#6d5c58]">{settings.consent}</p>}
            </div>
        </div>
    );
}

function Asked({ label, onRemove, children }: { label: string; onRemove: () => void; children: React.ReactNode }) {
    return (
        <div className="flex flex-col gap-1 px-2">
            <span className="flex items-center gap-2">
                <span className="min-w-0 flex-1">{children}</span>
                <button
                    type="button"
                    aria-label={`Don’t ask for ${label}`}
                    title="Remove"
                    onClick={onRemove}
                    className="grid size-6 flex-none cursor-pointer place-items-center rounded-md border-0 bg-transparent text-[#6d5c58] hover:bg-[#f3ebe1]"
                >
                    <Icon name="close" className="size-3.5" />
                </button>
            </span>
            <span className={box} />
        </div>
    );
}

function Next({ welcome, list }: { welcome: Props['welcome']; list: ContactList }) {
    const { base } = useWorkspace();
    const start = useStart();

    return (
        <Card>
            <div className="flex flex-wrap items-center gap-3">
                {welcome ? (
                    <>
                        <span>
                            People who join get <b className="font-semibold">{welcome.name}</b>
                        </span>
                        <Pill tone={welcome.status === 'active' ? 'ok' : 'neutral'}>
                            {welcome.status === 'active' ? 'On' : 'Off'}
                        </Pill>
                        <ButtonLink
                            variant={welcome.status === 'active' ? 'secondary' : 'primary'}
                            className="ml-auto"
                            href={`${base}/automations/${welcome.id}`}
                        >
                            {welcome.status === 'active' ? 'Open' : 'Finish it'}
                        </ButtonLink>
                    </>
                ) : (
                    <>
                        <span>
                            <b className="font-semibold">Next:</b> welcome them with an email
                        </span>
                        <Button className="ml-auto" onClick={() => start('welcome', list.id)}>
                            Set up welcome
                        </Button>
                    </>
                )}
            </div>
        </Card>
    );
}

function CopyHTML({ form }: { form: SignupForm }) {
    const toast = useToast();
    const { public_url } = usePage().props;
    const copy = async () => {
        await navigator.clipboard.writeText(embedCode(form, `${public_url}/f/${form.id}`));
        toast('Copied to clipboard');
    };

    return (
        <div className="flex items-center gap-3">
            <Button variant="secondary" onClick={() => void copy()}>
                Copy HTML
            </Button>
            <span className="text-ui text-ink-muted">Puts the form on your own site.</span>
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
