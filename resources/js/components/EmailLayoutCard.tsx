import { useForm } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Field, { TextareaField } from '@/components/ui/Field';
import Info from '@/components/ui/Info';
import Select from '@/components/ui/Select';
import SettingRow from '@/components/ui/SettingRow';
import { useWorkspace } from '@/lib/hooks';

export interface EmailLayout {
    logo_url: string;
    color: string;
    footer: string;
}

/** The look every Markdown email of the workspace shares. */
export default function EmailLayoutCard({
    layout,
    assets,
}: {
    layout: EmailLayout;
    assets: { filename: string; url: string }[];
}) {
    const { base } = useWorkspace();
    const form = useForm(layout);
    const logos = [
        { value: '', label: 'None' },
        ...assets.map(({ filename, url }) => ({ value: url, label: filename })),
    ];
    const logo = logos.find(({ value }) => value === layout.logo_url)?.label ?? 'From another address';
    const save = (
        <div>
            <Button
                onClick={() => form.put(`${base}/template-layout`, { preserveScroll: true })}
                disabled={form.processing || !form.isDirty}
            >
                Save
            </Button>
        </div>
    );

    return (
        <Card
            title={
                <>
                    Layout
                    <Info label="the layout">
                        <span>
                            Shared by every Markdown email in this workspace. Versions already saved keep the look they
                            had.
                        </span>
                    </Info>
                </>
            }
            flush
        >
            <SettingRow label="Logo" value={logo}>
                <Select
                    label="Image"
                    options={logos}
                    value={form.data.logo_url}
                    onChange={(url) => form.setData('logo_url', url)}
                    error={form.errors.logo_url}
                    hint="Upload it under Images first."
                />
                {save}
            </SettingRow>
            <SettingRow
                label="Colour"
                value={
                    <span className="inline-flex items-center gap-1.5">
                        <span className="size-3 rounded-full" style={{ background: layout.color }} />
                        {layout.color}
                    </span>
                }
            >
                <Field
                    label="Buttons and links"
                    type="color"
                    value={form.data.color}
                    onChange={(event) => form.setData('color', event.target.value)}
                    error={form.errors.color}
                />
                {save}
            </SettingRow>
            <SettingRow label="Footer" value={layout.footer || 'Unsubscribe link only'}>
                <TextareaField
                    label="Text"
                    rows={3}
                    placeholder="Acme Inc., 1 Main Street, Springfield"
                    hint="Your postal address goes here. US law asks for one in marketing email."
                    value={form.data.footer}
                    onChange={(event) => form.setData('footer', event.target.value)}
                    error={form.errors.footer}
                />
                {save}
            </SettingRow>
        </Card>
    );
}
