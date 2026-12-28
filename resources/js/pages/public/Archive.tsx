import { Head } from '@inertiajs/react';

import SignupFields from '@/components/public/SignupFields';
import Card from '@/components/ui/Card';
import PublicLayout from '@/layouts/PublicLayout';
import { longDay } from '@/lib/format';
import type { PublicForm } from '@/types';

interface Props {
    list: string;
    description: string | null;
    slug: string;
    issues: { id: string; subject: string; started_at: string }[];
    form: PublicForm | null;
    feed_url: string;
    turnstile_site_key: string;
}

export default function Archive({ list, description, slug, issues, form, feed_url, turnstile_site_key }: Props) {
    return (
        <PublicLayout title={list}>
            <Head>
                <link head-key="feed" rel="alternate" type="application/rss+xml" title={list} href={feed_url} />
            </Head>
            <div className="flex flex-col gap-3">
                <div className="flex flex-col gap-1.5">
                    <h1 className="m-0 text-2xl">{list}</h1>
                    {description && <p className="m-0 text-ink-muted">{description}</p>}
                </div>
                {form && (
                    <Card title="Get the next one by email">
                        <SignupFields form={form} siteKey={turnstile_site_key} />
                    </Card>
                )}
                <Card flush>
                    {issues.map((issue) => (
                        <a
                            key={issue.id}
                            href={`/a/${slug}/${issue.id}`}
                            className="flex items-baseline justify-between gap-3 border-b border-divider px-3.5 py-3 text-ink no-underline last:border-b-0 hover:bg-fill"
                        >
                            <span className="font-semibold">{issue.subject}</span>
                            <span className="flex-none text-ui text-ink-muted">{longDay(issue.started_at)}</span>
                        </a>
                    ))}
                    {issues.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing here yet.</p>}
                </Card>
                <a href={feed_url} className="text-ui">
                    RSS feed
                </a>
            </div>
        </PublicLayout>
    );
}
