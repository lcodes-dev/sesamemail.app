import { Head } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import SignupFields from '@/components/public/SignupFields';
import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import PublicLayout from '@/layouts/PublicLayout';
import { longDay } from '@/lib/format';
import type { PublicForm } from '@/types';

interface Issue {
    id: string;
    subject: string;
    started_at: string;
}

interface Props {
    list: string;
    description: string | null;
    slug: string;
    issues: Issue[];
    form: PublicForm | null;
    feed_url: string;
    turnstile_site_key: string;
}

const atOnce = 10;

export default function Archive({ list, description, slug, issues, form, feed_url, turnstile_site_key }: Props) {
    const [open, setOpen] = useState<string | null>(issues[0]?.id ?? null);
    const [shown, setShown] = useState(atOnce);

    return (
        <PublicLayout
            title={list}
            footer={
                <>
                    {form && (
                        <section id="subscribe" className="border-t border-line bg-fill px-5 py-10">
                            <div className="mx-auto flex max-w-[640px] flex-col gap-4">
                                <h2 className="m-0 text-xl">Get the next one by email</h2>
                                <SignupFields form={form} siteKey={turnstile_site_key} compact />
                            </div>
                        </section>
                    )}
                    <p className="m-0 px-5 py-5 text-center text-xs">
                        <a href={feed_url} className="text-ink-muted">
                            RSS feed
                        </a>
                    </p>
                </>
            }
            wide
            light
        >
            <Head>
                <link head-key="feed" rel="alternate" type="application/rss+xml" title={list} href={feed_url} />
            </Head>
            <div className="flex flex-col gap-5">
                <div className="flex items-start gap-4">
                    <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                        <h1 className="m-0 text-2xl">{list}</h1>
                        {description && <p className="m-0 text-ink-muted">{description}</p>}
                    </div>
                    {form && (
                        <a href="#subscribe" className="mt-1 flex-none font-semibold">
                            Subscribe
                        </a>
                    )}
                </div>
                <div className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
                    {issues.slice(0, shown).map((issue) => (
                        <IssueRow
                            key={issue.id}
                            issue={issue}
                            href={`/a/${slug}/${issue.id}`}
                            open={open === issue.id}
                            onToggle={() => setOpen(open === issue.id ? null : issue.id)}
                        />
                    ))}
                    {issues.length === 0 && <p className="m-0 px-4 py-5 text-ink-muted">Nothing here yet.</p>}
                </div>
                {issues.length > shown && (
                    <div className="text-center">
                        <Button variant="secondary" onClick={() => setShown(shown + atOnce)}>
                            Show older
                        </Button>
                    </div>
                )}
            </div>
        </PublicLayout>
    );
}

function IssueRow({
    issue,
    href,
    open,
    onToggle,
}: {
    issue: Issue;
    href: string;
    open: boolean;
    onToggle: () => void;
}) {
    const frame = useRef<HTMLIFrameElement>(null);
    const [height, setHeight] = useState(80);

    useEffect(() => {
        const element = frame.current;
        const measure = () => {
            const page = element?.contentDocument;
            if (page?.body && page.readyState === 'complete' && page.URL !== 'about:blank') {
                setHeight(page.documentElement.scrollHeight);
            }
        };
        // The newest issue comes rendered by the server, so it may have loaded already.
        measure();
        element?.addEventListener('load', measure);

        return () => element?.removeEventListener('load', measure);
    }, [open]);

    return (
        <article className="border-b border-divider last:border-b-0">
            <button
                type="button"
                aria-expanded={open}
                onClick={onToggle}
                className="flex w-full cursor-pointer items-center gap-3 border-0 bg-transparent px-4 py-3.5 text-left hover:bg-fill"
            >
                <span className="min-w-0 flex-1 font-semibold">{issue.subject}</span>
                <span className="flex-none text-ui text-ink-muted">{longDay(issue.started_at)}</span>
                <Icon name={open ? 'chevron-up' : 'chevron-down'} className="size-4 flex-none text-ink-muted" />
            </button>
            {open && (
                <div className="border-t border-divider">
                    <iframe
                        ref={frame}
                        title={issue.subject}
                        src={`${href}?inline=1`}
                        // Its scripts never run, so sharing the origin only lets this page measure it.
                        sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"
                        className="block w-full border-0 bg-white"
                        style={{ height }}
                    />
                    <p className="m-0 border-t border-divider px-4 py-2.5 text-right text-ui">
                        <a href={href}>Open on its own page</a>
                    </p>
                </div>
            )}
        </article>
    );
}
