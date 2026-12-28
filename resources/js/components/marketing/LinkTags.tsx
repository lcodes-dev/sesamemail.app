import Field, { CheckboxField } from '@/components/ui/Field';
import Tabs from '@/components/ui/Tabs';
import type { LinkTags } from '@/types';

export function linkTagsValue(tags: LinkTags) {
    return { missing: 'Added', overwrite: 'Replaced', off: 'Off' }[tags.mode];
}

export default function LinkTagsEditor({
    tags,
    campaign,
    onChange,
}: {
    tags: LinkTags;
    /** The campaign's name, which tags it unless they name it otherwise. */
    campaign: string;
    onChange: (tags: LinkTags) => void;
}) {
    const set = (change: Partial<LinkTags>) => onChange({ ...tags, ...change });

    return (
        <>
            <Tabs
                fullWidth
                options={{ missing: 'Add', overwrite: 'Replace', off: 'Off' }}
                value={tags.mode}
                onChange={(mode) => set({ mode })}
            />
            {tags.mode !== 'off' && (
                <>
                    <div className="grid grid-cols-2 gap-2">
                        <Field
                            label="Source"
                            value={tags.source}
                            maxLength={100}
                            onChange={(event) => set({ source: event.target.value })}
                        />
                        <Field
                            label="Medium"
                            value={tags.medium}
                            maxLength={100}
                            onChange={(event) => set({ medium: event.target.value })}
                        />
                    </div>
                    <Field
                        label="Campaign"
                        placeholder={campaign}
                        value={tags.campaign}
                        maxLength={100}
                        onChange={(event) => set({ campaign: event.target.value })}
                    />
                    <CheckboxField
                        label="Number the links, to tell them apart"
                        checked={tags.positions}
                        onChange={(event) => set({ positions: event.target.checked })}
                    />
                    <CheckboxField
                        label="Tag links to other sites too"
                        checked={tags.everywhere}
                        onChange={(event) => set({ everywhere: event.target.checked })}
                    />
                </>
            )}
        </>
    );
}
