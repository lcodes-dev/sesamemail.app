import { useRef, useState } from 'react';

import Icon, { type IconName } from '@/components/ui/Icon';

/** The title of links that become buttons in the email. */
const button = 'sesame-button';
const jinja = /(\{\{.*?\}\}|\{%.*?%\})/s;

/** Text people format as they write, kept as Markdown. */
export default function RichText({
    label,
    html,
    onChange,
    onUpload,
}: {
    label: string;
    /** What it starts with. */
    html: string;
    onChange: (markdown: string) => void;
    onUpload: (image: File, insert: (url: string) => void) => void;
}) {
    const editor = useRef<HTMLDivElement>(null);
    const file = useRef<HTMLInputElement>(null);
    const chosen = useRef<Range | null>(null);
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
                {tool('Image', 'image', () => file.current?.click())}
                <input
                    ref={file}
                    type="file"
                    hidden
                    accept="image/png,image/jpeg,image/gif,image/webp"
                    onChange={(event) => {
                        const image = event.target.files?.[0];
                        event.target.value = '';
                        if (image) {
                            onUpload(image, (url) => run('insertHTML', `<img src="${escapeHTML(url)}" alt="">`));
                        }
                    }}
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
                onPaste={(event) => {
                    event.preventDefault();
                    document.execCommand('insertText', false, event.clipboardData.getData('text/plain'));
                }}
                className="min-h-[220px] px-3.5 py-3 text-sm leading-relaxed outline-none [&_a]:underline [&_img]:max-w-full [&_p]:mt-0 [&_p]:mb-3"
            />
        </div>
    );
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
            return `![${literal(node.getAttribute('alt') ?? '')}](${node.getAttribute('src') ?? ''})`;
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
