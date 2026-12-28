import { Head, Link, router, usePage } from '@inertiajs/react';
import { Fragment, useCallback, useState } from 'react';

import CommandPalette, { usePaletteShortcut } from '@/components/CommandPalette';
import Icon, { type IconName } from '@/components/ui/Icon';
import { CountBadge, Logo, initials } from '@/components/ui/primitives';
import { ToastProvider } from '@/components/ui/Toast';
import type { Command } from '@/lib/commands';
import { toggleMode, useMode } from '@/lib/mode';

export type Section =
    | 'overview'
    | 'senders'
    | 'inbox'
    | 'templates'
    | 'campaigns'
    | 'automations'
    | 'audience'
    | 'events'
    | 'deliverability'
    | 'developers'
    | 'settings';

export interface NavItem {
    label: string;
    href: string;
    section: Section;
    group?: string;
    badge?: number;
    urgent?: boolean;
    locked?: boolean;
    also?: string[];
}

export interface Crumb {
    label: string;
    href: string;
}

interface Props {
    title: string;
    parent?: Crumb;
    nav: NavItem[];
    card?: { initials: string; name: string; context: string };
    switcher?: Crumb[];
    /** The actions ⌘K offers as soon as it opens; the rest it finds once typed into. */
    actions?: Command[];
    workspace?: { base: string; name: string; me: string };
    /** Fills the whole window, for a page that lays out its own panes. */
    bleed?: boolean;
    children: React.ReactNode;
}

const sectionColor = (section: Section) => `var(--section-${section})`;

const sectionTones: Record<Section, string> = {
    overview: 'bg-(--section-overview)',
    senders: 'bg-(--section-senders)',
    inbox: 'bg-(--section-inbox)',
    templates: 'bg-(--section-templates)',
    campaigns: 'bg-(--section-campaigns)',
    automations: 'bg-(--section-automations)',
    audience: 'bg-(--section-audience)',
    events: 'bg-(--section-events)',
    deliverability: 'bg-(--section-deliverability)',
    developers: 'bg-(--section-developers)',
    settings: 'bg-(--section-settings)',
};

export default function Shell({
    title,
    parent,
    nav,
    card,
    switcher = [],
    actions = [],
    workspace,
    bleed = false,
    children,
}: Props) {
    const { url } = usePage();
    const [palette, setPalette] = useState(false);
    const [menu, setMenu] = useState(false);
    const togglePalette = useCallback(() => setPalette((open) => !open), []);
    const mode = useMode();
    const path = url.split('?')[0];
    const current = nav.find((item) => isActive(item, path, nav));

    usePaletteShortcut(togglePalette);

    const common: Command[] = [
        ...actions,
        {
            label: `Switch to ${mode === 'dark' ? 'light' : 'dark'} mode`,
            hint: 'Switch',
            icon: mode === 'dark' ? 'sun' : 'moon',
            tone: 'bg-(--section-settings)',
            run: toggleMode,
        },
    ];
    const more: Command[] = [
        ...nav.map((item): Command => ({
            label: `Go to ${item.label}`,
            hint: 'Open',
            icon: item.section,
            tone: sectionTones[item.section],
            run: () => router.visit(item.href),
        })),
        ...switcher.map((item): Command => ({
            label: `Go to ${item.label}`,
            hint: 'Open',
            run: () => router.visit(item.href),
        })),
        { label: 'Log out', hint: 'Log out', icon: 'lock', run: () => router.delete('/logout') },
    ];

    return (
        <ToastProvider>
            <Head title={title} />
            <div className="min-h-screen md:grid md:grid-cols-[224px_minmax(0,1fr)]">
                <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-side-line bg-side px-4 md:hidden">
                    <Logo />
                    <PhoneButton label="Search or do…" icon="search" onClick={togglePalette} className="ml-auto" />
                    <PhoneButton label="Menu" icon="menu" onClick={() => setMenu(true)} />
                </header>
                {menu && <div className="fixed inset-0 z-40 bg-ink/30 md:hidden" onClick={() => setMenu(false)} />}
                <aside
                    className={`flex-col gap-0.5 border-r border-side-line bg-side px-2.5 py-3 text-ink md:sticky md:top-0 md:flex md:h-screen md:overflow-auto ${
                        menu ? 'fixed inset-y-0 left-0 z-50 flex w-[264px] overflow-auto' : 'hidden'
                    }`}
                >
                    <div className="flex items-center px-2 pt-0.5 pb-2.5">
                        <Logo />
                        <PhoneButton
                            label="Close menu"
                            icon="close"
                            onClick={() => setMenu(false)}
                            className="ml-auto"
                        />
                    </div>
                    {card && <WorkspaceCard card={card} switcher={switcher} />}
                    <button
                        type="button"
                        onClick={togglePalette}
                        className="mb-2.5 flex min-h-[34px] flex-none cursor-pointer items-center gap-2 rounded-lg border border-side-line bg-surface px-2.5 py-1.5 text-left text-side-muted max-md:hidden"
                    >
                        Search or do…
                        <kbd className="ml-auto font-mono text-[11px]">⌘K</kbd>
                    </button>
                    <Nav items={nav} current={current} />
                    <Footer mode={mode} showAdminLink={!card} />
                </aside>
                <main
                    className={
                        bleed
                            ? 'h-[calc(100dvh-56px)] w-full overflow-hidden md:h-screen'
                            : 'w-full max-w-[1220px] px-[clamp(16px,3vw,36px)] pt-[18px] pb-[60px]'
                    }
                    style={{ '--section': sectionColor(current?.section ?? 'overview') } as React.CSSProperties}
                >
                    {parent && (
                        <Link
                            href={parent.href}
                            className="mb-0.5 inline-block text-ui text-ink-muted no-underline hover:text-ink"
                        >
                            {parent.label} /
                        </Link>
                    )}
                    {children}
                </main>
            </div>
            {palette && (
                <CommandPalette common={common} more={more} workspace={workspace} onClose={() => setPalette(false)} />
            )}
        </ToastProvider>
    );
}

function isActive(item: NavItem, path: string, items: NavItem[]) {
    const isRoot = items.some((other) => other !== item && other.href.startsWith(`${item.href}/`));
    const within = (href: string) => path === href || path.startsWith(`${href}/`);

    return path === item.href || (!isRoot && within(item.href)) || (item.also ?? []).some(within);
}

function WorkspaceCard({ card, switcher }: { card: NonNullable<Props['card']>; switcher: Crumb[] }) {
    const [open, setOpen] = useState(false);

    return (
        <div className="relative mb-2">
            <button
                type="button"
                onClick={() => setOpen(!open)}
                disabled={switcher.length === 0}
                aria-expanded={open}
                className="flex min-h-10 w-full items-center gap-[9px] rounded-control border border-side-line bg-surface px-2 py-1.5 text-left text-ink enabled:cursor-pointer"
            >
                <span className="grid size-[26px] flex-none place-items-center rounded-lg bg-honey font-display text-[11px] font-bold text-bubble-ink">
                    {card.initials}
                </span>
                <span className="min-w-0 flex-1">
                    <b className="block truncate font-semibold">{card.name}</b>
                    <small className="block truncate text-xs text-side-muted">{card.context}</small>
                </span>
                {switcher.length > 0 && <span className="text-side-muted">↕</span>}
            </button>
            {open && (
                <div className="absolute inset-x-0 top-full z-20 mt-1 flex flex-col rounded-control border border-line bg-surface p-1 shadow-float">
                    {switcher.map((item) => (
                        <Link
                            key={item.href}
                            href={item.href}
                            className="rounded-lg px-2.5 py-1.5 text-ui text-ink no-underline hover:bg-fill hover:no-underline"
                        >
                            {item.label}
                        </Link>
                    ))}
                </div>
            )}
        </div>
    );
}

function Nav({ items, current }: { items: NavItem[]; current?: NavItem }) {
    return (
        <nav className="flex flex-col gap-0.5">
            {items.map((item, index) => (
                <Fragment key={item.href}>
                    {item.group && item.group !== items[index - 1]?.group && (
                        <div className="px-2 pt-3.5 pb-1 text-xs leading-4 font-semibold tracking-[.01em] text-side-muted">
                            {item.group}
                        </div>
                    )}
                    <NavLink item={item} active={item === current} />
                </Fragment>
            ))}
        </nav>
    );
}

function NavLink({ item, active }: { item: NavItem; active: boolean }) {
    return (
        <Link
            href={item.href}
            aria-current={active ? 'page' : undefined}
            style={{ '--c': sectionColor(item.section) } as React.CSSProperties}
            className={`group flex min-h-[34px] flex-none items-center gap-[9px] rounded-control py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline ${
                active ? 'bg-side-active text-side-active-ink' : 'text-ink hover:bg-side-hover'
            }`}
        >
            <Icon
                name={item.section}
                className={`seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 ${active ? '-rotate-12' : ''}`}
            />
            {item.label}
            {item.locked && <Icon name="lock" className="ml-auto size-3.5 text-ink-muted" />}
            {item.badge ? (
                <CountBadge count={item.badge} tone={item.urgent ? 'urgent' : 'surface'} className="ml-auto" />
            ) : null}
        </Link>
    );
}

function PhoneButton({
    label,
    icon,
    onClick,
    className = '',
}: {
    label: string;
    icon: IconName;
    onClick: () => void;
    className?: string;
}) {
    return (
        <button
            type="button"
            onClick={onClick}
            aria-label={label}
            className={`grid size-[38px] flex-none cursor-pointer place-items-center rounded-control border border-side-line bg-surface text-ink md:hidden ${className}`}
        >
            <Icon name={icon} className="size-5" />
        </button>
    );
}

function Footer({ mode, showAdminLink }: { mode: 'light' | 'dark'; showAdminLink: boolean }) {
    const { user, saas_enabled, support_email } = usePage().props;
    const next = mode === 'dark' ? 'light' : 'dark';

    return (
        <div className="relative mt-auto flex items-center gap-2 border-t border-side-line px-2 pt-2.5 pb-0.5">
            {user && (
                <details className="min-w-0">
                    <summary className="flex cursor-pointer list-none items-center gap-2 [&::-webkit-details-marker]:hidden">
                        <span className="grid size-7 flex-none place-items-center rounded-full bg-honey text-[11px] font-bold text-bubble-ink">
                            {initials(user.name)}
                        </span>
                        <span className="truncate">{user.name.split(' ')[0]}</span>
                    </summary>
                    <div className="absolute inset-x-0 bottom-full z-20 mb-2 overflow-hidden rounded-control border border-line bg-surface shadow-float">
                        <div className="border-b border-line px-3.5 py-2.5">
                            <div className="truncate font-semibold">{user.name}</div>
                            <div className="truncate text-xs text-ink-muted">{user.email}</div>
                        </div>
                        {showAdminLink && saas_enabled && user.platform_role && (
                            <Link
                                href="/admin"
                                className="block border-b border-line px-3.5 py-2.5 text-left text-ui text-ink no-underline hover:bg-fill hover:no-underline"
                            >
                                Platform admin
                            </Link>
                        )}
                        {support_email && (
                            <a
                                href={`mailto:${support_email}`}
                                className="block border-b border-line px-3.5 py-2.5 text-left text-ui text-ink no-underline hover:bg-fill hover:no-underline"
                            >
                                Contact support
                            </a>
                        )}
                        <Link
                            href="/logout"
                            method="delete"
                            as="button"
                            className="w-full cursor-pointer px-3.5 py-2.5 text-left text-ui hover:bg-fill"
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
