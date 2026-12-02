import { useToast } from '@/components/Toast';

export default function CopyField({ value }: { value: string }) {
    const toast = useToast();

    const copy = async () => {
        await navigator.clipboard.writeText(value);
        toast('Copied to clipboard');
    };

    return (
        <span className="flex min-w-0 items-center gap-1.5">
            <code className="min-w-0 flex-1 truncate rounded-md border border-line bg-subtle px-2 py-1 font-mono text-xs">
                {value}
            </code>
            <button
                type="button"
                onClick={() => void copy()}
                className="h-[26px] shrink-0 cursor-pointer rounded-md border border-field bg-surface px-2 text-[11.5px] font-medium hover:bg-subtle"
            >
                Copy
            </button>
        </span>
    );
}
