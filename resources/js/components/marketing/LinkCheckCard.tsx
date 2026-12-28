import { router } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Info from '@/components/ui/Info';
import Pill, { type Tone } from '@/components/ui/Pill';
import { ago } from '@/lib/format';
import { usePollWhile } from '@/lib/hooks';
import type { LinkCheck, LinkResult } from '@/types';

const verdicts: Record<LinkResult['verdict'], { label: string; tone: Tone; order: number }> = {
    broken: { label: 'Broken', tone: 'bad', order: 0 },
    warning: { label: 'Look at it', tone: 'warn', order: 1 },
    unsure: { label: 'Couldn’t check', tone: 'neutral', order: 2 },
    ok: { label: 'Works', tone: 'ok', order: 3 },
};

export default function LinkCheckCard({ check, path }: { check: LinkCheck | null; path: string }) {
    const running = check?.started_at != null;
    const results = [...(check?.results ?? [])].sort((a, b) => verdicts[a.verdict].order - verdicts[b.verdict].order);
    const working = results.filter((result) => result.verdict === 'ok').length;

    usePollWhile(running, 2000, ['link_check']);

    return (
        <Card
            title="Links"
            description={
                running
                    ? 'Checking…'
                    : check?.checked_at
                      ? `${working} of ${results.length} work · checked ${ago(check.checked_at)}`
                      : 'Not checked yet'
            }
            actions={
                <Button
                    variant="secondary"
                    disabled={running}
                    onClick={() => router.post(`${path}/link-checks`, {}, { preserveScroll: true })}
                >
                    {check?.checked_at ? 'Check again' : 'Check links'}
                </Button>
            }
            flush
        >
            {results.length > working || (check?.notes.length ?? 0) > 0 ? (
                <table className="data-table">
                    <tbody>
                        {results
                            .filter((result) => result.verdict !== 'ok')
                            .map((result) => (
                                <tr key={result.url}>
                                    <td className="max-w-0">
                                        <a
                                            href={result.url}
                                            target="_blank"
                                            rel="noopener noreferrer"
                                            className="block truncate font-semibold"
                                        >
                                            {result.url}
                                        </a>
                                        <span className="flex items-center gap-1 text-ui text-ink-muted">
                                            {result.reason}
                                            {result.chain.length > 0 && (
                                                <Info label="where it leads">
                                                    {[result.url, ...result.chain].map((step, index) => (
                                                        <span key={`${index}-${step}`} className="break-all">
                                                            {index + 1}. {step}
                                                        </span>
                                                    ))}
                                                </Info>
                                            )}
                                        </span>
                                    </td>
                                    <td className="w-0 text-right">
                                        <Pill tone={verdicts[result.verdict].tone}>
                                            {verdicts[result.verdict].label}
                                        </Pill>
                                    </td>
                                </tr>
                            ))}
                        {check?.notes.map((note) => (
                            <tr key={note}>
                                <td colSpan={2} className="text-ui wrap-break-word text-ink-muted">
                                    {note}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            ) : null}
        </Card>
    );
}
