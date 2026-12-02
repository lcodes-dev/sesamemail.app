import { Head, Link, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Logo from '@/components/Logo';
import { ToastProvider } from '@/components/Toast';

export interface NavGroup {
    group: string;
    items: { label: string; href: string; badge?: number }[];
}

export interface Crumb {
    label: string;
    href: string;
}

interface Props {
    title: string;
    parent?: Crumb;
    nav: NavGroup[];
    card: { initials: string; name: string; context: string };
    switcher?: { label: string; href: string }[];
    chip: string;
    footer?: React.ReactNode;
    children: React.ReactNode;
}

export default function Shell({ title, parent, nav, card, switcher = [], chip, footer, children }: Props) {
    const { user } = usePage().props;

    return (
        <ToastProvider>
            <Head title={title} />
            <div className="flex min-h-screen">
                <aside className="sticky top-0 flex h-screen w-[232px] flex-none flex-col gap-3.5 border-r border-line px-3 py-3.5">
                    <div className="px-2 py-1">
                        <Logo />
                    </div>
                    <WorkspaceCard card={card} switcher={switcher} />
                    <Nav groups={nav} />
                    {footer}
                </aside>
                <main className="flex min-w-0 flex-1 flex-col">
                    <header className="sticky top-0 z-10 flex h-14 flex-none items-center justify-between gap-3 border-b border-line bg-page px-7">
                        <div className="flex min-w-0 items-center gap-2">
                            {parent && (
                                <>
                                    <Link href={parent.href} className="text-ink-muted hover:text-ink">
                                        {parent.label}
                                    </Link>
                                    <span className="text-[#b5b3ad]">/</span>
                                </>
                            )}
                            <span className="truncate font-semibold">{title}</span>
                        </div>
                        <div className="flex items-center gap-3">
                            <div className="flex h-7 items-center gap-1.5 rounded-control border border-line bg-surface px-2.5 font-mono text-[11.5px] whitespace-nowrap text-ink-soft">
                                <span className="size-1.5 rounded-full bg-ok-dot" />
                                {chip}
                            </div>
                            {user && <AccountMenu name={user.name} email={user.email} />}
                        </div>
                    </header>
                    <div className="flex-1">
                        <div className="mx-auto max-w-[1240px] px-8 pt-7 pb-[72px]">{children}</div>
                    </div>
                </main>
            </div>
        </ToastProvider>
    );
}

function AccountMenu({ name, email }: { name: string; email: string }) {
    return (
        <details className="relative">
            <summary className="grid size-7 cursor-pointer list-none place-items-center rounded-full bg-ink text-[11px] font-semibold text-white [&::-webkit-details-marker]:hidden">
                {initials(name)}
            </summary>
            <div className="absolute right-0 mt-2 w-56 overflow-hidden rounded-card border border-line bg-surface shadow-[0_8px_24px_rgba(0,0,0,.08)]">
                <div className="border-b border-divider px-3.5 py-2.5">
                    <div className="truncate font-medium">{name}</div>
                    <div className="truncate text-xs text-ink-muted">{email}</div>
                </div>
                <Link
                    href="/logout"
                    method="delete"
                    as="button"
                    className="w-full cursor-pointer px-3.5 py-2.5 text-left text-[13px] hover:bg-subtle"
                >
                    Log out
                </Link>
            </div>
        </details>
    );
}

export function initials(name: string) {
    return name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((word) => word[0]?.toUpperCase())
        .join('');
}

function WorkspaceCard({ card, switcher }: { card: Props['card']; switcher: Crumb[] }) {
    const [open, setOpen] = useState(false);

    const body = (
        <>
            <div className="grid size-7 place-items-center rounded-control bg-[oklch(0.93_0.04_265)] text-xs font-semibold text-[oklch(0.42_0.16_265)]">
                {card.initials}
            </div>
            <div className="min-w-0 flex-1 text-left">
                <div className="truncate text-[13px] font-semibold">{card.name}</div>
                <div className="truncate font-mono text-[11px] text-ink-muted">{card.context}</div>
            </div>
            {switcher.length > 0 && <span className="text-ink-muted">↕</span>}
        </>
    );

    if (switcher.length === 0) {
        return <div className="flex items-center gap-2.5 rounded-[9px] border border-line bg-surface p-2">{body}</div>;
    }

    return (
        <div className="relative">
            <button
                type="button"
                onClick={() => setOpen(!open)}
                aria-expanded={open}
                className="flex w-full cursor-pointer items-center gap-2.5 rounded-[9px] border border-line bg-surface p-2 hover:bg-subtle"
            >
                {body}
            </button>
            {open && (
                <div className="absolute inset-x-0 top-full z-20 mt-1 flex flex-col rounded-[9px] border border-line bg-surface p-1 shadow-[0_10px_30px_rgba(0,0,0,.08)]">
                    {switcher.map((item) => (
                        <Link
                            key={item.href}
                            href={item.href}
                            className="rounded-md px-2.5 py-1.5 text-[13px] text-ink no-underline hover:bg-fill hover:no-underline"
                        >
                            {item.label}
                        </Link>
                    ))}
                </div>
            )}
        </div>
    );
}

function Nav({ groups }: { groups: NavGroup[] }) {
    const { url } = usePage();
    const path = url.split('?')[0];

    return (
        <nav className="flex flex-1 flex-col gap-3.5 overflow-x-hidden overflow-y-auto">
            {groups.map((group) => (
                <div key={group.group} className="flex flex-col gap-px">
                    <div className="px-2.5 pb-1 text-[11px] font-medium tracking-[.02em] text-ink-muted">
                        {group.group}
                    </div>
                    {group.items.map((item) => {
                        const active = path === item.href;

                        return (
                            <Link
                                key={item.href}
                                href={item.href}
                                className={`flex h-8 items-center justify-between rounded-control px-2.5 text-[13.5px] no-underline hover:bg-fill hover:no-underline ${
                                    active
                                        ? 'bg-surface font-medium text-ink shadow-[0_1px_2px_rgba(0,0,0,.06)]'
                                        : 'text-ink-soft'
                                }`}
                            >
                                <span>{item.label}</span>
                                {item.badge ? (
                                    <span className="grid h-[18px] min-w-[18px] place-items-center rounded-[9px] bg-ink px-[5px] text-[10.5px] font-semibold text-white">
                                        {item.badge}
                                    </span>
                                ) : null}
                            </Link>
                        );
                    })}
                </div>
            ))}
        </nav>
    );
}
