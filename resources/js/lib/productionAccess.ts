export type MailType = 'transactional' | 'marketing' | 'both';

export type AddressSource = 'app' | 'double_opt_in' | 'migrated';

export interface Draft {
    workspace: string;
    mail_type: MailType;
    domain: string | null;
    sends: string[];
    per_day: number;
    per_second: number;
    contacts: number;
    contact: string;
    granted: string | null;
}

export type ReadinessKey =
    | 'domain'
    | 'dkim'
    | 'dmarc'
    | 'mail_from'
    | 'website'
    | 'events'
    | 'suppression'
    | 'test_sends';

export interface ReadinessCheck {
    key: ReadinessKey;
    ready: boolean;
    recommended: boolean;
    detail?: string;
    record?: string;
    problem?: 'unreachable' | 'placeholder' | 'other_domain' | 'no_privacy_policy';
    identity_id?: string;
}

export interface Answers {
    workspace: string;
    mailType: MailType;
    domain: string | null;
    sends: string[];
    source: AddressSource;
    provider: string;
    perDay: number;
    perSecond: number;
    granted: string | null;
    readiness: ReadinessCheck[];
}

export function supportCaseUrl(caseId: string) {
    return `https://support.console.aws.amazon.com/support/home#/case/?displayId=${encodeURIComponent(caseId)}`;
}

/** The short names of what a check is, for the "Fix the open items" step after a decline. */
export const checkNames: Record<ReadinessKey, string> = {
    domain: 'sending domain',
    dkim: 'DKIM',
    dmarc: 'DMARC record',
    mail_from: 'custom MAIL FROM',
    website: 'website',
    events: 'bounce and complaint events',
    suppression: 'account suppression list',
    test_sends: 'test sends',
};

const freeMail =
    /@(gmail|googlemail|yahoo|ymail|hotmail|outlook|live|msn|aol|icloud|me|mac|gmx|proton|protonmail|mail|yandex|zoho)\.[a-z.]+$/i;

export function isFreeMail(address: string) {
    return freeMail.test(address.trim());
}

function list(items: string[]) {
    if (items.length <= 1) {
        return items.join('');
    }

    return `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

function lowerFirst(text: string) {
    return /^[A-Z][a-z]/.test(text) ? text[0].toLowerCase() + text.slice(1) : text;
}

const mailTypeWords: Record<MailType, string> = {
    transactional: 'transactional',
    marketing: 'marketing',
    both: 'transactional and marketing',
};

/** The records of the sending domain that are in place, for the answer's "Domain" part. */
function verifiedRecords(readiness: ReadinessCheck[]) {
    const ready = (key: ReadinessKey) => readiness.some((check) => check.key === key && check.ready);

    return [ready('dkim') && 'DKIM', ready('mail_from') && 'SPF', ready('dmarc') && 'DMARC'].filter(
        (record): record is string => Boolean(record),
    );
}

/** The answer AWS reads, written only from what the person said and what Sesame checked, in the order AWS asks. */
export function writeAnswer(answers: Answers) {
    const marketing = answers.mailType !== 'transactional';
    const from = answers.domain ? ` from ${answers.domain}` : '';
    const sends = answers.sends.length > 0 ? `: ${list(answers.sends.map(lowerFirst))}` : '';
    const sections: [string, string][] = [];

    sections.push([
        'What we send',
        `${answers.workspace} sends ${mailTypeWords[answers.mailType]} email${from}${sends}.` +
            (answers.mailType === 'marketing' ? '' : ' Transactional email is triggered by customers’ own actions.'),
    ]);

    const source = {
        app: 'People sign up in our app.',
        double_opt_in: 'People join through a signup form and confirm their address by email (double opt-in).',
        migrated: `We’re moving from ${answers.provider.trim() || 'another provider'}, where everyone on our lists opted in.`,
    }[answers.source];
    sections.push([
        'Where addresses come from',
        `${source}${marketing ? ' Marketing goes only to customers who opted in.' : ''} We don’t buy, rent or scrape lists.`,
    ]);

    sections.push([
        'Volume',
        `About ${answers.perDay.toLocaleString('en-US')} emails a day, peaking at ${answers.perSecond.toLocaleString('en-US')} per second.` +
            (answers.granted ? ` We already send from ${answers.granted} in production.` : ''),
    ]);

    if (marketing) {
        sections.push([
            'Opting out',
            'Every marketing email has a one-click unsubscribe link and List-Unsubscribe headers (RFC 8058). Unsubscribes take effect at once.',
        ]);
    }

    sections.push([
        'Bounces and complaints',
        'SES events come back to Sesame through SNS. Addresses that bounce or complain are suppressed automatically, and the SES account-level suppression list is on.',
    ]);

    const records = verifiedRecords(answers.readiness);
    if (answers.domain && records.length > 0) {
        sections.push(['Domain', `${answers.domain} has ${list(records)}.`]);
    }

    return sections.map(([heading, body]) => `${heading}\n${body}`).join('\n\n');
}

/** A closing part for a reply after a decline, stating only what is true of the setup today. */
export function whatWeChanged(readiness: ReadinessCheck[], domain: string | null) {
    const records = verifiedRecords(readiness);
    const website = readiness.find((check) => check.key === 'website');
    const facts = [
        domain && records.length > 0 && `${domain} has ${list(records)}`,
        website?.ready && 'our website loads and links our privacy policy',
    ].filter((fact): fact is string => Boolean(fact));
    const setup = facts.length > 0 ? ` Today ${list(facts)}.` : '';

    return `What we changed\nWe went through our setup again against AWS’s guidance.${setup} The answer above describes how we send now.`;
}

/** Splits an answer back into its parts for display: each part's first line is its heading. */
export function answerSections(answer: string) {
    return answer
        .split(/\n\s*\n/)
        .map((part) => part.trim())
        .filter(Boolean)
        .map((part) => {
            const [heading, ...body] = part.split('\n');

            return body.length > 0 ? { heading, body: body.join(' ') } : { heading: null, body: heading };
        });
}
