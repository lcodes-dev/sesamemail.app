export default function Kbd({ children }: { children: React.ReactNode }) {
    return (
        <kbd className="inline-grid h-[18px] min-w-[18px] place-items-center rounded border border-line bg-surface px-1 font-mono text-[10.5px] leading-none font-medium text-ink-muted">
            {children}
        </kbd>
    );
}
