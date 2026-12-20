import { Link, usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import { GitHubMark, githubUrl } from '@/components/site/GitHub';
import HeroIcon from '@/components/site/HeroIcon';
import Wordmark from '@/components/site/Wordmark';
import type { SharedProps } from '@/types';

export const products = [
    { href: '/send', name: 'Send', line: 'Transactional email over a REST API' },
    { href: '/inbox', name: 'Inbox', line: 'A shared inbox for your team' },
    { href: '/marketing', name: 'Marketing', line: 'Lists, signup forms and campaigns' },
    { href: '/aws', name: 'Bring your own AWS', line: 'How Sesame uses your SES account' },
];

export default function SiteHeader() {
    const page = usePage<SharedProps>();
    const { user } = page.props;
    const url = page.url;
    const [open, setOpen] = useState<'product' | 'menu' | null>(null);
    const product = useRef<HTMLDivElement>(null);
    const onProduct = products.some((p) => url.startsWith(p.href));

    useEffect(() => setOpen(null), [url]);
    useEffect(() => {
        if (open !== 'product') {
            return;
        }
        const close = (event: MouseEvent) => {
            if (!product.current?.contains(event.target as Node)) {
                setOpen(null);
            }
        };
        document.addEventListener('click', close);

        return () => document.removeEventListener('click', close);
    }, [open]);

    return (
        <header id="site-header" className={open === 'menu' ? 'menu-open' : ''}>
            <div className="wrap">
                <Wordmark />
                <nav className="nav" aria-label="Main">
                    <div className="nav-product" ref={product}>
                        <button
                            type="button"
                            className={onProduct || open === 'product' ? 'on' : ''}
                            aria-expanded={open === 'product'}
                            onClick={() => setOpen(open === 'product' ? null : 'product')}
                        >
                            Product <HeroIcon name="chevron-down" variant="micro" />
                        </button>
                        {open === 'product' && (
                            <div className="nav-menu">
                                {products.map((p) => (
                                    <Link
                                        key={p.href}
                                        href={p.href}
                                        className={url.startsWith(p.href) ? 'on' : undefined}
                                    >
                                        <b>{p.name}</b>
                                        <span>{p.line}</span>
                                    </Link>
                                ))}
                            </div>
                        )}
                    </div>
                    <Link href="/pricing" className={url.startsWith('/pricing') ? 'on' : ''}>
                        Pricing
                    </Link>
                    <Link href="/developers" className={url.startsWith('/developers') ? 'on' : ''}>
                        Developers
                    </Link>
                    <Link href="/self-hosting" className={url.startsWith('/self-hosting') ? 'on' : ''}>
                        Self-host
                    </Link>
                    <Link href="/docs/api">Docs</Link>
                </nav>
                <div className="head-actions">
                    <a className="gh-chip" href={githubUrl} aria-label="Sesame on GitHub">
                        <span className="gh-l">
                            <GitHubMark />
                            GitHub
                        </span>
                        <span className="gh-r">
                            <span className="star">★</span>Star
                        </span>
                    </a>
                    {user ? (
                        <Link className="btn honey sm" href="/overview">
                            Open Sesame
                        </Link>
                    ) : (
                        <>
                            <Link className="login" href="/login">
                                Log in
                            </Link>
                            <Link className="btn honey sm" href="/register">
                                Start free trial
                            </Link>
                        </>
                    )}
                    <button
                        type="button"
                        className="menu-btn"
                        aria-label={open === 'menu' ? 'Close menu' : 'Menu'}
                        aria-expanded={open === 'menu'}
                        onClick={() => setOpen(open === 'menu' ? null : 'menu')}
                    >
                        <HeroIcon name={open === 'menu' ? 'x-mark' : 'bars-3'} />
                    </button>
                </div>
            </div>
            {open === 'menu' && (
                <nav className="mobile-menu" aria-label="Main">
                    {products.map((p) => (
                        <Link key={p.href} href={p.href}>
                            {p.name}
                        </Link>
                    ))}
                    <Link href="/pricing">Pricing</Link>
                    <Link href="/developers">Developers</Link>
                    <Link href="/self-hosting">Self-host</Link>
                    <Link href="/docs/api">Docs</Link>
                    <a href={githubUrl}>GitHub</a>
                    {!user && <Link href="/login">Log in</Link>}
                </nav>
            )}
        </header>
    );
}
