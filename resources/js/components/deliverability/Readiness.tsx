import { Link } from '@inertiajs/react';

import Card from '@/components/ui/Card';
import Info from '@/components/ui/Info';
import Pill from '@/components/ui/Pill';
import { useWorkspace } from '@/lib/hooks';

export interface DomainReadiness {
    id: string;
    name: string;
    checks: { name: string; state: 'ok' | 'warn' | 'bad'; text: string; fixable: boolean }[];
}

export default function Readiness({ domains }: { domains?: DomainReadiness[] }) {
    const { base } = useWorkspace();

    if (!domains) {
        return <Card>{<p className="m-0 text-ui text-ink-muted">Checking your domains…</p>}</Card>;
    }
    if (domains.length === 0) {
        return (
            <Card>
                <p className="m-0 text-ui text-ink-muted">
                    Nothing to check yet. <Link href={`${base}/identities`}>Add a domain</Link> to send from first.
                </p>
            </Card>
        );
    }

    return (
        <div className="flex flex-col gap-3">
            {domains.map((domain) => {
                const problems = domain.checks.filter((check) => check.state !== 'ok');
                const fine = domain.checks.filter((check) => check.state === 'ok');
                const bad = problems.some((check) => check.state === 'bad');

                return (
                    <Card
                        key={domain.id}
                        title={
                            <>
                                {domain.name}
                                <Pill tone={bad ? 'bad' : problems.length > 0 ? 'warn' : 'ok'}>
                                    {problems.length === 0 ? 'Ready' : `${problems.length} to look at`}
                                </Pill>
                            </>
                        }
                        flush
                    >
                        {problems.map((check) => (
                            <div
                                key={check.name}
                                className="flex min-h-11 items-center gap-3 border-b border-divider px-3.5 py-2 text-ui last:border-b-0"
                            >
                                <span
                                    className={`size-2 flex-none rounded-full ${check.state === 'bad' ? 'bg-bad' : 'bg-warn'}`}
                                />
                                <b className="flex-none font-semibold">{check.name}</b>
                                <span className="min-w-0 flex-1 text-ink-muted">{check.text}</span>
                                {check.fixable && (
                                    <Link
                                        href={`${base}/identities/${domain.id}`}
                                        className="font-semibold whitespace-nowrap text-ink"
                                    >
                                        Fix
                                    </Link>
                                )}
                            </div>
                        ))}
                        <div className="flex min-h-11 items-center gap-1 px-3.5 py-2 text-ui text-ink-muted">
                            {fine.length} {fine.length === 1 ? 'check is' : 'checks are'} fine
                            <Info label="The checks that are fine">
                                {fine.map((check) => (
                                    <span key={check.name}>
                                        <b>{check.name}</b>{' '}
                                        <span className="break-words text-ink-muted">{check.text}</span>
                                    </span>
                                ))}
                            </Info>
                        </div>
                    </Card>
                );
            })}
            <p className="m-0 px-1 text-xs text-ink-muted">
                Gmail never says who marked an email as spam, so its complaints aren’t in these numbers.{' '}
                <a href="https://postmaster.google.com" target="_blank" rel="noreferrer">
                    Google Postmaster Tools
                </a>{' '}
                shows them.
            </p>
        </div>
    );
}
