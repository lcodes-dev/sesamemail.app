import { useState } from 'react';

import ImagePicker, { imageIn, type PickedImage } from '@/components/email/ImagePicker';
import { useInsert } from '@/components/email/VariableField';
import Variables, { type VariableSource } from '@/components/email/Variables';
import Icon, { type IconName } from '@/components/ui/Icon';
import Info from '@/components/ui/Info';
import { escapeHTML, markdownImage } from '@/components/ui/RichText';

const widths = { small: 160, medium: 320 };

function htmlImage({ url, alt, size }: PickedImage) {
    const width = size === 'full' ? '' : ` width="${widths[size]}"`;

    return `<img src="${escapeHTML(url)}" alt="${escapeHTML(alt)}"${width} style="max-width:100%;height:auto">`;
}

/** An email's source, Markdown or HTML, with buttons for the parts nobody should have to type. */
export default function SourceField({
    format,
    value,
    onChange,
    source,
    error,
}: {
    format: 'markdown' | 'html';
    value: string;
    onChange: (value: string) => void;
    source: VariableSource;
    error?: string;
}) {
    const { field, insert, selected, onFocus } = useInsert(value, onChange);
    const [picking, setPicking] = useState<{ file?: File } | null>(null);
    const label = format === 'markdown' ? 'Text' : 'HTML';
    const tool = (name: string, icon: IconName, press: () => void) => (
        <button
            type="button"
            aria-label={name}
            title={name}
            onMouseDown={(event) => event.preventDefault()}
            onClick={press}
            className="grid size-8 cursor-pointer place-items-center rounded-lg border-0 bg-transparent text-ink-muted hover:bg-fill hover:text-ink"
        >
            <Icon name={icon} className="size-4" />
        </button>
    );
    const drop = (event: React.SyntheticEvent, files: FileList) => {
        const file = imageIn(files);
        if (file) {
            event.preventDefault();
            setPicking({ file });
        }
    };

    return (
        <div className="flex flex-col gap-1.5">
            <span className="flex items-center gap-1 text-ui font-semibold text-ink-muted">
                {label}
                {format === 'markdown' && (
                    <Info label="Markdown">
                        <MarkdownHelp />
                    </Info>
                )}
            </span>
            <div
                className={`overflow-hidden rounded-lg border bg-surface focus-within:border-primary ${error ? 'border-bad' : 'border-line'}`}
            >
                <div className="flex items-center gap-0.5 border-b border-divider p-1">
                    {format === 'markdown' && (
                        <>
                            {tool('Bold', 'bold', () => insert(`**${selected() || 'bold'}**`))}
                            {tool('Link', 'link', () => insert(`[${selected() || 'link'}](https://)`))}
                        </>
                    )}
                    {tool('Image', 'image', () => setPicking({}))}
                    <Variables source={source} onInsert={insert} className="ml-auto" />
                </div>
                <textarea
                    ref={field}
                    aria-label={label}
                    aria-invalid={error ? true : undefined}
                    rows={16}
                    value={value}
                    onFocus={onFocus}
                    onChange={(event) => onChange(event.target.value)}
                    onDrop={(event) => drop(event, event.dataTransfer.files)}
                    onPaste={(event) =>
                        !event.clipboardData.types.includes('text/plain') && drop(event, event.clipboardData.files)
                    }
                    className="block w-full resize-y border-0 bg-transparent px-3 py-2 font-mono text-base outline-none sm:text-ui"
                />
            </div>
            {error && <span className="text-xs text-bad">{error}</span>}
            {picking && (
                <ImagePicker
                    file={picking.file}
                    onPick={(image) => {
                        setPicking(null);
                        insert(format === 'markdown' ? `\n\n${markdownImage(image)}\n\n` : htmlImage(image));
                    }}
                    onClose={() => setPicking(null)}
                />
            )}
        </div>
    );
}

function MarkdownHelp() {
    return (
        <span className="flex flex-col gap-1 font-mono text-xs">
            <span># Heading</span>
            <span>**bold** and *italic*</span>
            <span>[link](https://…)</span>
            <span>{'[Button]{.button}(https://…)'}</span>
            <span>![what it shows](https://…)</span>
            <span>{'![smaller]{.small}(https://…)'}</span>
            <span>- a list</span>
            <span>&gt; a quote</span>
            <span>---</span>
        </span>
    );
}
