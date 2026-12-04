import { Head, Link, router, usePage } from '@inertiajs/react';
import { useCallback, useState } from 'react';

import CommandPalette, { type Command, usePaletteShortcut } from '@/components/CommandPalette';
import Icon, { type IconName } from '@/components/Icon';
import Logo from '@/components/Logo';
import { ToastProvider } from '@/components/Toast';
import { toggleMode, useMode } from '@/lib/mode';

export type Section =
    | 'overview'
    | 'senders'
    | 'keys'
    | 'direct'
    | 'regions'
    | 'templates'
    | 'campaigns'
    | 'audience'
    | 'events'
    | 'suppressions'
    | 'webhooks'
    | 'settings';

export interface NavItem {
    label: string;
    href: string;
    section: Section;
    badge?: number;
}

export interface NavGroup {
    group?: string;
    items: NavItem[];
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
    switcher?: Crumb[];
    actions?: Crumb[];
    children: React.ReactNode;
}

const sectionColor = (section: Section) => `var(--section-${section})`;

export default function Shell({ title, parent, nav, card, switcher = [], actions = [], children }: Props) {
    const { url } = usePage();
    const [palette, setPalette] = useState(false);
    const togglePalette = useCallback(() => setPalette((open) => !open), []);
    const mode = useMode();
    const path = url.split('?')[0];
    const items = nav.flatMap((group) => group.items);
    const current = items.find((item) => isActive(item, path, items));

    usePaletteShortcut(togglePalette);

    const commands: Command[] = [
        { label: `Switch to ${mode === 'dark' ? 'light' : 'dark'} mode`, hint: 'do', run: toggleMode },
        ...actions.map((action) => ({
            label: action.label,
            hint: 'do' as const,
            run: () => router.visit(action.href),
        })),
        ...[...items, ...switcher].map((item) => ({
            label: `Go to ${item.label}`,
            hint: 'open' as const,
            run: () => router.visit(item.href),
        })),
        { label: 'Log out', hint: 'do', run: () => router.delete('/logout') },
    ];

    return (
        <ToastProvider>
            <Head title={title} />
            <div className="min-h-screen md:grid md:grid-cols-[224px_minmax(0,1fr)]">
                <aside className="flex gap-0.5 border-side-line bg-side px-2.5 py-3 text-ink max-md:items-center max-md:overflow-x-auto max-md:p-2 md:sticky md:top-0 md:h-screen md:flex-col md:overflow-auto md:border-r">
                    <div className="px-2 pt-0.5 pb-2.5 max-md:hidden">
                        <Logo />
                    </div>
                    <WorkspaceCard card={card} switcher={switcher} />
                    <button
                        type="button"
                        onClick={togglePalette}
                        className="mb-2.5 flex min-h-[34px] flex-none cursor-pointer items-center gap-2 rounded-lg border border-side-line bg-surface px-2.5 py-1.5 text-left text-side-muted max-md:mr-1 max-md:mb-0"
                    >
                        Search or do…
                        <kbd className="ml-auto font-mono text-[11px] max-md:hidden">⌘K</kbd>
                    </button>
                    <Nav groups={nav} current={current} />
                    <Footer mode={mode} />
                </aside>
                <main
                    className="w-full max-w-[1220px] px-[clamp(16px,3vw,36px)] pt-[18px] pb-[60px]"
                    style={{ '--section': sectionColor(current?.section ?? 'overview') } as React.CSSProperties}
                >
                    {parent && (
                        <Link
                            href={parent.href}
                            className="mb-0.5 inline-block pl-[22px] text-[13px] text-ink-muted no-underline hover:text-ink"
                        >
                            {parent.label} /
                        </Link>
                    )}
                    {children}
                </main>
            </div>
            {palette && <CommandPalette commands={commands} onClose={() => setPalette(false)} />}
        </ToastProvider>
    );
}

function isActive(item: NavItem, path: string, items: NavItem[]) {
    const isRoot = items.some((other) => other !== item && other.href.startsWith(`${item.href}/`));

    return path === item.href || (!isRoot && path.startsWith(`${item.href}/`));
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

    return (
        <div className="relative mb-2 max-md:hidden">
            <button
                type="button"
                onClick={() => setOpen(!open)}
                disabled={switcher.length === 0}
                aria-expanded={open}
                className="flex min-h-10 w-full items-center gap-[9px] rounded-[10px] border border-side-line bg-surface px-2 py-1.5 text-left text-ink enabled:cursor-pointer"
            >
                <span className="grid size-[26px] flex-none place-items-center rounded-lg bg-honey font-display text-[11px] font-bold text-bubble-ink">
                    {card.initials}
                </span>
                <span className="min-w-0 flex-1">
                    <b className="block truncate font-semibold">{card.name}</b>
                    <small className="block truncate text-[11.5px] text-side-muted">{card.context}</small>
                </span>
                {switcher.length > 0 && <span className="text-side-muted">↕</span>}
            </button>
            {open && (
                <div className="absolute inset-x-0 top-full z-20 mt-1 flex flex-col rounded-[10px] border border-line bg-surface p-1 shadow-float">
                    {switcher.map((item) => (
                        <Link
                            key={item.href}
                            href={item.href}
                            className="rounded-lg px-2.5 py-1.5 text-[13px] text-ink no-underline hover:bg-fill hover:no-underline"
                        >
                            {item.label}
                        </Link>
                    ))}
                </div>
            )}
        </div>
    );
}

function Nav({ groups, current }: { groups: NavGroup[]; current?: NavItem }) {
    return (
        <nav className="flex gap-0.5 max-md:flex-row md:flex-col">
            {groups.map((group, index) => (
                <div key={group.group ?? index} className="flex gap-0.5 max-md:flex-row md:flex-col">
                    {group.group && (
                        <h6 className="mx-2.5 mt-2.5 mb-[3px] text-[11px] font-semibold text-side-muted max-md:hidden">
                            {group.group}
                        </h6>
                    )}
                    {group.items.map((item) => (
                        <NavLink key={item.href} item={item} active={item === current} />
                    ))}
                </div>
            ))}
        </nav>
    );
}

const navIcons: Record<Section, IconName> = {
    overview: 'overview',
    senders: 'senders',
    keys: 'keys',
    direct: 'direct',
    regions: 'regions',
    templates: 'templates',
    campaigns: 'campaigns',
    audience: 'audience',
    events: 'events',
    suppressions: 'suppressions',
    webhooks: 'webhooks',
    settings: 'settings',
};

function NavLink({ item, active }: { item: NavItem; active: boolean }) {
    return (
        <Link
            href={item.href}
            aria-current={active ? 'page' : undefined}
            style={{ '--c': sectionColor(item.section) } as React.CSSProperties}
            className={`group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline ${
                active ? 'bg-side-active text-side-active-ink' : 'text-ink hover:bg-side-hover'
            }`}
        >
            <Icon
                name={navIcons[item.section]}
                className={`seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 ${active ? '-rotate-12' : ''}`}
            />
            {item.label}
            {item.badge ? (
                <span className="ml-auto rounded-full bg-surface px-[7px] text-[11px] leading-[18px] font-semibold text-ink-muted">
                    {item.badge}
                </span>
            ) : null}
        </Link>
    );
}

function Footer({ mode }: { mode: 'light' | 'dark' }) {
    const { user } = usePage().props;
    const next = mode === 'dark' ? 'light' : 'dark';

    return (
        <div className="flex items-center gap-2 border-side-line px-2 pt-2.5 pb-0.5 md:mt-auto md:border-t">
            {user && (
                <details className="relative min-w-0 max-md:hidden">
                    <summary className="flex cursor-pointer list-none items-center gap-2 [&::-webkit-details-marker]:hidden">
                        <span className="grid size-7 flex-none place-items-center rounded-full bg-honey text-[11px] font-bold text-bubble-ink">
                            {initials(user.name)}
                        </span>
                        <span className="truncate">{user.name.split(' ')[0]}</span>
                    </summary>
                    <div className="absolute bottom-full left-0 mb-2 w-56 overflow-hidden rounded-[10px] border border-line bg-surface shadow-float">
                        <div className="border-b border-line px-3.5 py-2.5">
                            <div className="truncate font-semibold">{user.name}</div>
                            <div className="truncate text-xs text-ink-muted">{user.email}</div>
                        </div>
                        <Link
                            href="/logout"
                            method="delete"
                            as="button"
                            className="w-full cursor-pointer px-3.5 py-2.5 text-left text-[13px] hover:bg-fill"
                        >
                            Log out
                        </Link>
                    </div>
                </details>
            )}
            <button
                type="button"
                onClick={toggleMode}
                aria-label={`Switch to ${next} mode`}
                title={`Switch to ${next} mode`}
                className="ml-auto grid size-[34px] flex-none cursor-pointer place-items-center rounded-full border border-side-line bg-transparent text-side-muted hover:text-ink"
            >
                <Icon name={mode === 'dark' ? 'sun' : 'moon'} className="size-[17px]" />
            </button>
        </div>
    );
}
