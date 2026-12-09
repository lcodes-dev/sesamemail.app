import Switch from '@/components/Switch';

export default function AutoReply({
    enabled,
    text,
    onToggle,
    onText,
}: {
    enabled: boolean;
    text: string;
    onToggle: (enabled: boolean) => void;
    onText: (text: string) => void;
}) {
    return (
        <div className="flex flex-col gap-2 rounded-[10px] border border-line bg-surface px-3 py-2.5">
            <div className="flex items-center gap-2">
                <span className="flex-1">
                    <b className="block text-[13.5px]">Send an automatic reply</b>
                    <small className="block text-xs text-ink-muted">Lets people know their message arrived.</small>
                </span>
                <Switch checked={enabled} onChange={onToggle} label="Send an automatic reply" />
            </div>
            {enabled && (
                <textarea
                    value={text}
                    onChange={(event) => onText(event.target.value)}
                    rows={2}
                    aria-label="Automatic reply"
                    className="rounded-lg border border-line bg-surface px-3 py-2 text-[13px] outline-none focus:border-primary"
                />
            )}
            <small className="text-xs text-ink-muted">
                <code className="font-mono">{'#{{conversation.number}}'}</code> becomes the conversation’s number.
            </small>
        </div>
    );
}
