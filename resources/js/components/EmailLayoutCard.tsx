import { useForm } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import ImagePicker from '@/components/email/ImagePicker';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Field, { TextareaField } from '@/components/ui/Field';
import Info from '@/components/ui/Info';
import SettingRow from '@/components/ui/SettingRow';
import Tabs from '@/components/ui/Tabs';
import { useWorkspace } from '@/lib/hooks';

export interface EmailLayout {
    logo_url: string;
    logo_size: '' | 'small' | 'medium' | 'large';
    logo_align: '' | 'left' | 'center';
    color: string;
    footer: string;
}

/** The look every Markdown email of the workspace shares. */
export default function EmailLayoutCard({
    layout,
    onChange,
}: {
    layout: EmailLayout;
    /** What it would look like, or null once there's nothing to save. */
    onChange: (layout: EmailLayout | null) => void;
}) {
    const { base } = useWorkspace();
    const form = useForm(layout);
    const { data } = form;
    const [picking, setPicking] = useState(false);
    const tell = useEffectEvent(onChange);
    const key = form.isDirty ? JSON.stringify(data) : '';
    useEffect(() => tell(key ? (JSON.parse(key) as EmailLayout) : null), [key]);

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
                        <span>Every Markdown email in this workspace has this look, the ones already written too.</span>
                    </Info>
                </>
            }
            flush
        >
            <SettingRow
                label="Logo"
                value={
                    layout.logo_url ? (
                        <img
                            src={layout.logo_url}
                            alt="Your logo"
                            className="h-6 max-w-32 rounded bg-white object-contain"
                        />
                    ) : (
                        'None'
                    )
                }
            >
                {data.logo_url === '' ? (
                    <div>
                        <Button variant="secondary" onClick={() => setPicking(true)}>
                            Add a logo
                        </Button>
                    </div>
                ) : (
                    <>
                        <div className="grid h-20 place-items-center overflow-hidden rounded-control border border-line bg-white p-2">
                            <img src={data.logo_url} alt="Your logo" className="h-16 max-w-full object-contain" />
                        </div>
                        <div className="flex gap-2">
                            <Button variant="secondary" onClick={() => setPicking(true)}>
                                Change
                            </Button>
                            <Button variant="secondary" onClick={() => form.setData('logo_url', '')}>
                                Remove
                            </Button>
                        </div>
                        <Tabs
                            fullWidth
                            options={{ small: 'Small', medium: 'Medium', large: 'Large' }}
                            value={data.logo_size || 'medium'}
                            onChange={(size) => form.setData('logo_size', size)}
                        />
                        <Tabs
                            fullWidth
                            options={{ left: 'Left', center: 'Centre' }}
                            value={data.logo_align || 'left'}
                            onChange={(align) => form.setData('logo_align', align)}
                        />
                    </>
                )}
                {form.errors.logo_url && <span className="text-xs text-bad">{form.errors.logo_url}</span>}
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
                    value={data.color}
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
                    value={data.footer}
                    onChange={(event) => form.setData('footer', event.target.value)}
                    error={form.errors.footer}
                />
                {save}
            </SettingRow>
            {picking && (
                <ImagePicker
                    logo
                    title={data.logo_url ? 'Change the logo' : 'Add a logo'}
                    action="Use this"
                    start={data.logo_url ? { url: data.logo_url, alt: '', size: 'full' } : undefined}
                    onPick={({ url }) => {
                        form.setData('logo_url', url);
                        setPicking(false);
                    }}
                    onClose={() => setPicking(false)}
                />
            )}
        </Card>
    );
}
