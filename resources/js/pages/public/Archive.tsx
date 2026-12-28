import { Head } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import SignupFields from '@/components/public/SignupFields';
import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import { day, longDay } from '@/lib/format';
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
    const [open, setOpen] = useState<string | null>(null);
    const [shown, setShown] = useState(atOnce);
    const [latest, ...older] = issues;

    return (
        <div className="flex min-h-screen flex-col" data-always-light>
            <Head title={list}>
                <link head-key="feed" rel="alternate" type="application/rss+xml" title={list} href={feed_url} />
            </Head>
            <main className={`flex flex-1 flex-col gap-5 pt-9 pb-14 sm:pt-[72px] sm:pb-[72px] ${column}`}>
                <header className="mb-3 flex items-baseline gap-4">
                    <div className="min-w-0 flex-1">
                        <h1 className="m-0 text-[26px]">{list}</h1>
                        {description && <p className="mt-1.5 mb-0 text-ink-muted">{description}</p>}
                    </div>
                    {form && (
                        <a href="#subscribe" className={quiet}>
                            Subscribe
                        </a>
                    )}
                </header>
                {latest ? (
                    <article className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
                        <div className="px-5 pt-5 sm:px-8 sm:pt-8">
                            <p className="m-0 flex justify-between gap-4 text-ui text-ink-muted">
                                {sentOn(latest)}
                                <a href={`/a/${slug}/${latest.id}`} className={quiet}>
                                    Open on its own page
                                </a>
                            </p>
                            <h2 className="mt-3 mb-4 text-[26px] leading-tight font-extrabold sm:text-3xl">
                                {latest.subject}
                            </h2>
                        </div>
                        <Email issue={latest} href={`/a/${slug}/${latest.id}`} />
                    </article>
                ) : (
                    <p className="m-0 text-ink-muted">Nothing here yet.</p>
                )}
                {older.length > 0 && (
                    <div className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
                        {older.slice(0, shown).map((issue) => (
                            <article key={issue.id} className="border-b border-divider last:border-b-0">
                                <button
                                    type="button"
                                    aria-expanded={open === issue.id}
                                    onClick={() => setOpen(open === issue.id ? null : issue.id)}
                                    className="flex w-full cursor-pointer items-center gap-3 border-0 bg-transparent px-5 py-4 text-left hover:bg-fill sm:px-8"
                                >
                                    <span className="flex min-w-0 flex-1 flex-col gap-x-4 sm:flex-row sm:items-baseline">
                                        <b className="flex-1 text-base font-semibold text-balance">{issue.subject}</b>
                                        <span className="flex-none text-ui text-ink-muted">{sentOn(issue)}</span>
                                    </span>
                                    <Icon
                                        name={open === issue.id ? 'chevron-up' : 'chevron-down'}
                                        className="size-4 flex-none text-ink-muted"
                                    />
                                </button>
                                {open === issue.id && (
                                    <>
                                        <Email issue={issue} href={`/a/${slug}/${issue.id}`} />
                                        <p className="m-0 px-5 py-3 text-right sm:px-8">
                                            <a href={`/a/${slug}/${issue.id}`} className={quiet}>
                                                Open on its own page
                                            </a>
                                        </p>
                                    </>
                                )}
                            </article>
                        ))}
                    </div>
                )}
                {older.length > shown && (
                    <div className="text-center">
                        <Button variant="secondary" onClick={() => setShown(shown + atOnce)}>
                            Show older
                        </Button>
                    </div>
                )}
            </main>
            {form && (
                <section id="subscribe" className="border-y border-line bg-fill py-9 sm:py-[52px]">
                    <div className={`flex flex-col gap-4 ${column}`}>
                        <h2 className="m-0 text-[22px]">Get the next one by email</h2>
                        <SignupFields form={form} siteKey={turnstile_site_key} band />
                    </div>
                </section>
            )}
            <footer className={`flex items-center justify-between py-5 text-xs text-ink-muted ${column}`}>
                <a href={feed_url} className={quiet}>
                    RSS
                </a>
                Sent with Sesame
            </footer>
        </div>
    );
}

function sentOn({ started_at }: Issue) {
    return new Date(started_at).getUTCFullYear() === new Date().getUTCFullYear()
        ? day(started_at)
        : longDay(started_at);
}

const column = 'mx-auto box-border w-full max-w-[672px] px-4';
const quiet = 'flex-none text-ui font-semibold text-ink-soft underline';

/** An issue as it was sent. Its scripts never run, so sharing the origin only lets this page measure it. */
function Email({ issue, href }: { issue: Issue; href: string }) {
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
    }, []);

    return (
        <iframe
            ref={frame}
            title={issue.subject}
            src={`${href}?inline=1`}
            sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"
            className="block w-full border-0 border-t border-solid border-divider bg-white"
            style={{ height }}
        />
    );
}
