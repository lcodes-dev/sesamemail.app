import { useRef, useState } from 'react';

import ImagePicker, { imageIn, type ImageSize, type PickedImage } from '@/components/email/ImagePicker';
import Variables, { type VariableSource } from '@/components/email/Variables';
import Icon, { type IconName } from '@/components/ui/Icon';

/** The title of links that become buttons in the email. */
const button = 'sesame-button';
const titleOf = (size: ImageSize) => (size === 'full' ? '' : `sesame-${size}`);
const sizeOf = (image: HTMLImageElement) => (/^sesame-(small|medium)$/.exec(image.title)?.[1] ?? 'full') as ImageSize;
const jinja = /(\{\{.*?\}\}|\{%.*?%\})/s;

/** Text people format as they write, kept as Markdown. */
export default function RichText({
    label,
    html,
    source,
    onChange,
}: {
    label: string;
    /** What it starts with. */
    html: string;
    source: VariableSource;
    onChange: (markdown: string) => void;
}) {
    const editor = useRef<HTMLDivElement>(null);
    const chosen = useRef<Range | null>(null);
    /** The image being added, from a file that was dropped or pasted, or the one being changed. */
    const [picking, setPicking] = useState<{ file?: File; element?: HTMLImageElement } | null>(null);
    const [link, setLink] = useState<string | null>(null);
    const [start] = useState(html || '<p><br></p>');

    const changed = () => editor.current && onChange(markdownOf(editor.current));
    const remember = () => {
        const selection = window.getSelection();
        chosen.current = selection?.rangeCount ? selection.getRangeAt(0).cloneRange() : null;
    };
    // The browser's own commands keep undo working, which changing the page by hand would not.
    const run = (command: string, value?: string) => {
        editor.current?.focus();
        const selection = window.getSelection();
        if (chosen.current && editor.current?.contains(chosen.current.commonAncestorContainer)) {
            selection?.removeAllRanges();
            selection?.addRange(chosen.current);
        } else if (editor.current) {
            selection?.selectAllChildren(editor.current);
            selection?.collapseToEnd();
        }
        document.execCommand(command, false, value);
        chosen.current = null;
        changed();
    };
    const addLink = () => {
        const url = link?.trim() ?? '';
        setLink(null);
        if (url === '') {
            return;
        }
        const address = /^([a-z]+:|\{\{)/i.test(url) ? url : `https://${url}`;
        if (chosen.current?.collapsed) {
            run('insertHTML', `<a href="${escapeHTML(address)}">${escapeHTML(url)}</a>`);
        } else {
            run('createLink', address);
        }
    };
    const place = ({ url, alt, size }: PickedImage) => {
        const image = picking?.element;
        setPicking(null);
        if (image) {
            Object.assign(image, { src: url, alt, title: titleOf(size) });
            changed();
        } else {
            run('insertHTML', `<img src="${escapeHTML(url)}" alt="${escapeHTML(alt)}" title="${titleOf(size)}"><br>`);
        }
    };
    const tool = (name: string, icon: IconName, press: () => void) => (
        <button
            type="button"
            aria-label={name}
            title={name}
            onMouseDown={(event) => {
                event.preventDefault();
                remember();
            }}
            onClick={press}
            className="grid size-8 cursor-pointer place-items-center rounded-lg border-0 bg-transparent text-ink-muted hover:bg-fill hover:text-ink"
        >
            <Icon name={icon} className="size-4" />
        </button>
    );

    return (
        <div className="overflow-hidden rounded-control border border-line bg-surface focus-within:border-primary">
            <div className="flex items-center gap-0.5 border-b border-divider p-1">
                {tool('Bold', 'bold', () => run('bold'))}
                {tool('Link', 'link', () => setLink(''))}
                {tool('Image', 'image', () => setPicking({}))}
                <Variables
                    source={source}
                    onOpen={remember}
                    onInsert={(text) => run('insertText', text)}
                    className="ml-auto"
                />
            </div>
            {link !== null && (
                <div className="flex gap-2 border-b border-divider p-2">
                    <input
                        autoFocus
                        aria-label="Link address"
                        placeholder="https://"
                        value={link}
                        onChange={(event) => setLink(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === 'Enter') {
                                event.preventDefault();
                                addLink();
                            }
                        }}
                        className="h-8 min-w-0 flex-1 rounded-lg border border-line bg-page px-2 text-ui outline-none focus:border-primary"
                    />
                    <button
                        type="button"
                        onClick={addLink}
                        className="cursor-pointer border-0 bg-transparent text-ui font-semibold text-ink"
                    >
                        Add link
                    </button>
                </div>
            )}
            <div
                ref={editor}
                role="textbox"
                aria-multiline
                aria-label={label}
                contentEditable
                suppressContentEditableWarning
                dangerouslySetInnerHTML={{ __html: start }}
                onFocus={() => document.execCommand('defaultParagraphSeparator', false, 'p')}
                onInput={changed}
                onClick={(event) => {
                    if (event.target instanceof HTMLImageElement) {
                        setPicking({ element: event.target });
                    }
                }}
                onDrop={(event) => {
                    const image = imageIn(event.dataTransfer.files);
                    if (image) {
                        event.preventDefault();
                        remember();
                        setPicking({ file: image });
                    }
                }}
                onPaste={(event) => {
                    event.preventDefault();
                    const image = imageIn(event.clipboardData.files);
                    if (image && !event.clipboardData.types.includes('text/plain')) {
                        remember();
                        setPicking({ file: image });
                        return;
                    }
                    document.execCommand('insertText', false, event.clipboardData.getData('text/plain'));
                }}
                className="min-h-[220px] px-3.5 py-3 text-sm leading-relaxed outline-none [&_a]:underline [&_img]:max-w-full [&_img]:cursor-pointer [&_img]:rounded-md [&_img[title=sesame-medium]]:w-3/5 [&_img[title=sesame-small]]:w-[30%] [&_p]:mt-0 [&_p]:mb-3"
            />
            {picking && (
                <ImagePicker
                    title={picking.element ? 'Change the image' : undefined}
                    action={picking.element ? 'Change' : undefined}
                    file={picking.file}
                    start={
                        picking.element && {
                            url: picking.element.src,
                            alt: picking.element.alt,
                            size: sizeOf(picking.element),
                        }
                    }
                    onPick={place}
                    onClose={() => setPicking(null)}
                />
            )}
        </div>
    );
}

/** An image in the Markdown emails are kept in. */
export function markdownImage({ url, alt, size }: PickedImage) {
    return `![${literal(alt)}]${size === 'full' ? '' : `{.${size}}`}(${url})`;
}

export function escapeHTML(text: string) {
    return text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
}

const literal = (text: string) =>
    text
        .split(jinja)
        .map((part, index) => (index % 2 ? part : part.replace(/[\\`*_[\]<>~|&]/g, '\\$&')))
        .join('');

function around(mark: string, text: string) {
    const [, before, inner, after] = /^(\s*)(.*?)(\s*)$/s.exec(text) ?? [];

    return inner ? `${before}${mark}${inner}${mark}${after}` : text;
}

function inline(node: Node): string {
    if (node.nodeType === Node.TEXT_NODE) {
        return literal((node.textContent ?? '').replaceAll('\u00a0', ' ').replaceAll('\n', ' '));
    }
    if (!(node instanceof HTMLElement)) {
        return '';
    }
    const text = [...node.childNodes].map(inline).join('');
    switch (node.tagName) {
        case 'BR':
            return '\\\n';
        case 'B':
        case 'STRONG':
            return around('**', text);
        case 'I':
        case 'EM':
            return around('*', text);
        case 'DEL':
        case 'S':
            return around('~~', text);
        case 'A': {
            const href = node.getAttribute('href') ?? '';

            return node.title === button ? `[${text}]{.button}(${href})` : `[${text}](${href})`;
        }
        case 'IMG':
            return node instanceof HTMLImageElement
                ? markdownImage({ url: node.getAttribute('src') ?? '', alt: node.alt, size: sizeOf(node) })
                : '';
    }

    return text;
}

const blocks = ['P', 'DIV', 'H1', 'H2', 'H3', 'UL', 'OL', 'BLOCKQUOTE', 'HR', 'PRE'];

/** What the editor shows, as the Markdown an email is kept in. */
export function markdownOf(root: Node): string {
    const parts: string[] = [];
    let line = '';
    const finish = () => {
        const text = line.replace(/(\\\n)+$/, '').trim();
        if (text !== '') {
            parts.push(text.replace(/^(#|\+|-|=)/, '\\$1').replace(/^(\d+)([.)])/, '$1\\$2'));
        }
        line = '';
    };
    for (const node of root.childNodes) {
        if (!(node instanceof HTMLElement) || !blocks.includes(node.tagName)) {
            line += inline(node);
            continue;
        }
        finish();
        const heading = /^H([1-3])$/.exec(node.tagName)?.[1];
        if (heading) {
            parts.push(`${'#'.repeat(Number(heading))} ${inline(node).trim()}`);
        } else if (node.tagName === 'HR') {
            parts.push('---');
        } else if (node.tagName === 'UL' || node.tagName === 'OL') {
            parts.push(
                [...node.children]
                    .map((item, index) => {
                        const mark = node.tagName === 'UL' ? '- ' : `${index + 1}. `;

                        return mark + markdownOf(item).replaceAll('\n', `\n${' '.repeat(mark.length)}`);
                    })
                    .join('\n'),
            );
        } else if (node.tagName === 'BLOCKQUOTE') {
            parts.push(
                markdownOf(node)
                    .split('\n')
                    .map((text) => `> ${text}`)
                    .join('\n'),
            );
        } else if (node.tagName === 'PRE') {
            parts.push('```\n' + (node.textContent ?? '').trimEnd() + '\n```');
        } else {
            parts.push(markdownOf(node));
        }
    }
    finish();

    return parts.filter(Boolean).join('\n\n');
}
