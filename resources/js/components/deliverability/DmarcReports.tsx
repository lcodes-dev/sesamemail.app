import { Link } from '@inertiajs/react';

import { percent } from '@/components/Stats';
import CopyField from '@/components/ui/CopyField';
import Pill from '@/components/ui/Pill';
import SettingRow from '@/components/ui/SettingRow';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

export interface DmarcDomain {
    name: string;
    record: string;
    policy: string;
    /** Its DMARC record already asks for reports to be sent here. */
    published: boolean;
    address: string;
    total: number;
    passed: number;
    sources: { name: string; total: number; passed: number; sesame: boolean }[];
}

const fine = (domain: DmarcDomain) => domain.total > 0 && domain.passed / domain.total >= 0.98;
const waiting = (domain: DmarcDomain) => domain.published && domain.total === 0;

function summary(domain: DmarcDomain) {
    if (fine(domain)) {
        return `${domain.name} passing`;
    }
    if (domain.total > 0) {
        return `${domain.name} ${percent(domain.passed, domain.total, 0)} passing`;
    }

    return waiting(domain) ? `${domain.name} on, first reports in a day or two` : `${domain.name} not on`;
}

/** Who sends in the name of each domain, as mailbox providers report it. */
export default function DmarcReports({
    domains,
    open,
    onToggle,
}: {
    domains?: DmarcDomain[];
    open: boolean;
    onToggle: (open: boolean) => void;
}) {
    const unsure = (domains ?? []).some((domain) => !fine(domain) && !waiting(domain));

    if (domains?.length === 0) {
        return null;
    }

    return (
        <SettingRow
            label="DMARC reports"
            open={open}
            onToggle={onToggle}
            value={
                <span className={unsure ? 'text-warn' : ''}>
                    {domains ? domains.map(summary).join(' · ') : 'Checking…'}
                </span>
            }
            info={
                <>
                    <span>Who sends email as your domains, and whether it passes.</span>
                    <span>
                        Once everything you use passes, you can change <b>p=none</b> to <b>p=quarantine</b> so that
                        forged mail goes to spam.
                    </span>
                </>
            }
        >
            {(domains ?? []).map((domain) => (
                <Domain key={domain.name} domain={domain} />
            ))}
        </SettingRow>
    );
}

function Domain({ domain }: { domain: DmarcDomain }) {
    const { base } = useWorkspace();

    return (
        <div className="flex flex-col gap-2 text-ui">
            <b className="font-semibold">{domain.name}</b>
            {domain.sources.length > 0 && (
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Sent by</th>
                            <th>Emails in 30 days</th>
                            <th>Proved</th>
                        </tr>
                    </thead>
                    <tbody>
                        {domain.sources.map((source) => (
                            <tr key={source.name}>
                                <td className="break-all">{source.sesame ? 'Amazon SES, with Sesame' : source.name}</td>
                                <td className="tabular-nums">{number(source.total)}</td>
                                <td>
                                    <Pill
                                        tone={
                                            source.passed === source.total ? 'ok' : source.passed > 0 ? 'warn' : 'bad'
                                        }
                                    >
                                        {percent(source.passed, source.total, 0)}
                                    </Pill>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}
            {!domain.address ? (
                <span className="text-ink-muted">
                    Sesame needs to receive email at this domain first.{' '}
                    <Link href={`${base}/identities`}>Set up receiving</Link>
                </span>
            ) : (
                !domain.published && (
                    <>
                        <span className="text-ink-muted">
                            Set the TXT record at <code className="font-mono">{domain.record}</code> to:
                        </span>
                        <CopyField value={domain.policy} />
                    </>
                )
            )}
            {domain.published && domain.total === 0 && <span className="text-ink-muted">No reports yet.</span>}
        </div>
    );
}
