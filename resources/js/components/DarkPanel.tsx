export default function DarkPanel({ children }: { children: React.ReactNode }) {
    return (
        <div className="flex flex-wrap items-center gap-[18px] rounded-xl bg-panel px-[22px] py-5 text-panel-ink">
            {children}
        </div>
    );
}
