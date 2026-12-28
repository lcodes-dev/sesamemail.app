import { useInsert } from '@/components/email/VariableField';
import Variables from '@/components/email/Variables';
import Switch from '@/components/ui/Switch';

export default function AutoReply({
    enabled,
    text,
    onToggle,
    onText,
    title = 'Send an automatic reply',
    hint = 'Lets people know their message arrived.',
}: {
    enabled: boolean;
    text: string;
    onToggle: (enabled: boolean) => void;
    onText: (text: string) => void;
    title?: string;
    hint?: string;
}) {
    const { field, insert, onFocus } = useInsert(text, onText);

    return (
        <div className="flex flex-col gap-2 rounded-control border border-line bg-surface px-3 py-2.5">
            <div className="flex items-center gap-2">
                <span className="flex-1">
                    <b className="block text-ui">{title}</b>
                    <small className="block text-xs text-ink-muted">{hint}</small>
                </span>
                <Switch checked={enabled} onChange={onToggle} label={title} />
            </div>
            {enabled && (
                <textarea
                    ref={field}
                    onFocus={onFocus}
                    value={text}
                    onChange={(event) => onText(event.target.value)}
                    rows={2}
                    aria-label={title}
                    className="rounded-lg border border-line bg-surface px-3 py-2 text-ui outline-none focus:border-primary"
                />
            )}
            {enabled && (
                <Variables
                    source={{ fixed: [{ text: '{{conversation.number}}', label: 'Conversation number' }] }}
                    onInsert={insert}
                    className="self-start"
                />
            )}
        </div>
    );
}
