import Switch from '@/components/Switch';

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
    return (
        <div className="flex flex-col gap-2 rounded-[10px] border border-line bg-surface px-3 py-2.5">
            <div className="flex items-center gap-2">
                <span className="flex-1">
                    <b className="block text-[13.5px]">{title}</b>
                    <small className="block text-xs text-ink-muted">{hint}</small>
                </span>
                <Switch checked={enabled} onChange={onToggle} label={title} />
            </div>
            {enabled && (
                <textarea
                    value={text}
                    onChange={(event) => onText(event.target.value)}
                    rows={2}
                    aria-label={title}
                    className="rounded-lg border border-line bg-surface px-3 py-2 text-[13px] outline-none focus:border-primary"
                />
            )}
            <small className="text-xs text-ink-muted">
                <code className="font-mono">{'#{{conversation.number}}'}</code> becomes the conversation’s number.
            </small>
        </div>
    );
}
