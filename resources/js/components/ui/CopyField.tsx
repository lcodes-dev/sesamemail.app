import { useToast } from '@/components/ui/Toast';

export default function CopyField({ value, masked = false }: { value: string; masked?: boolean }) {
    const toast = useToast();

    const copy = async () => {
        await navigator.clipboard.writeText(value);
        toast('Copied to clipboard');
    };

    return (
        <span className="flex min-w-0 items-center gap-1.5">
            <code className="min-w-0 flex-1 truncate rounded-md border border-line bg-fill px-2 py-1 font-mono text-xs">
                {masked ? `${value.slice(0, 6)}${'•'.repeat(16)}${value.slice(-4)}` : value}
            </code>
            <button
                type="button"
                onClick={() => void copy()}
                className="h-[26px] shrink-0 cursor-pointer rounded-[7px] border border-line bg-surface px-2 text-xs font-semibold hover:bg-fill"
            >
                Copy
            </button>
        </span>
    );
}
