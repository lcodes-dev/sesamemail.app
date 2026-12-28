import Icon from '@/components/ui/Icon';
import { fileSize } from '@/lib/format';

const chip = 'flex max-w-full items-center gap-2 rounded-lg border border-line px-3 py-2 text-ui';

/** A file of a message: one to download, one about to be sent, or one no longer kept. */
export default function FileChip({
    name,
    size,
    href,
    onRemove,
    gone = false,
}: {
    name: string;
    size: number;
    href?: string;
    onRemove?: () => void;
    gone?: boolean;
}) {
    const file = (
        <>
            <Icon name="templates" className="size-4 shrink-0 text-ink-muted" />
            <b className="truncate">{name}</b>
            <span className="shrink-0 text-ink-muted">{gone ? 'No longer available' : fileSize(size)}</span>
        </>
    );
    if (href && !gone) {
        return (
            <a href={href} className={`${chip} text-ink no-underline hover:bg-fill`}>
                {file}
            </a>
        );
    }

    return (
        <span className={`${chip} ${gone ? 'text-ink-muted' : 'text-ink'}`}>
            {file}
            {onRemove && (
                <button
                    type="button"
                    aria-label={`Remove ${name}`}
                    onClick={onRemove}
                    className="-mr-1 flex cursor-pointer items-center rounded border-0 bg-transparent p-0.5 text-ink-muted hover:text-ink"
                >
                    <Icon name="close" className="size-3.5" />
                </button>
            )}
        </span>
    );
}
