import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import { FormDrawer } from '@/components/ui/Drawer';
import Field, { CheckboxField, TextareaField } from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import ProgressBar from '@/components/ui/ProgressBar';
import RadioCards from '@/components/ui/RadioCards';
import Tabs from '@/components/ui/Tabs';
import { useWorkspace } from '@/lib/hooks';
import {
    type AddressSource,
    type Draft,
    type MailType,
    type ReadinessCheck,
    answerSections,
    isFreeMail,
    writeAnswer,
} from '@/lib/productionAccess';

const mailTypes: Record<MailType, string> = {
    transactional: 'Transactional',
    marketing: 'Marketing',
    both: 'Both',
};

const steps = ['Ready to ask?', 'About your email', 'Review and send'] as const;

export default function RequestProductionAccess({
    region,
    base,
    draft,
    readiness,
    onClose,
}: {
    region: string;
    base: string;
    draft: Draft;
    readiness: ReadinessCheck[] | undefined;
    onClose: () => void;
}) {
    const [step, setStep] = useState(0);
    const [sends, setSends] = useState(draft.sends);
    const [source, setSource] = useState<AddressSource>('app');
    const [provider, setProvider] = useState('');
    const [perDay, setPerDay] = useState(String(draft.per_day));
    const [perSecond, setPerSecond] = useState(String(draft.per_second));
    const [editing, setEditing] = useState(false);
    const form = useForm({
        region,
        mail_type: draft.mail_type,
        website_url: draft.domain ? `https://${draft.domain}` : '',
        use_case: '',
        contact: draft.contact,
        follows_aws_policy: false,
        handles_bounces: false,
    });
    const errors = form.errors as Record<string, string | undefined>;
    const contactError = Object.entries(errors).find(([key]) => key.startsWith('contacts'))?.[1];

    const answer = () =>
        writeAnswer({
            workspace: draft.workspace,
            mailType: form.data.mail_type,
            domain: draft.domain,
            sends,
            source,
            provider,
            perDay: Number(perDay.replace(/\D/g, '')) || 0,
            perSecond: Number(perSecond.replace(/\D/g, '')) || 0,
            granted: draft.granted,
            readiness: readiness ?? [],
        });

    const next = () => {
        if (step === 1 && !editing) {
            form.setData('use_case', answer());
        }
        setStep(step + 1);
    };
    const submit = () => {
        if (step < 2) {
            next();
            return;
        }
        form.transform(({ contact, ...data }) => ({ ...data, contacts: contact.trim() ? [contact.trim()] : [] }));
        form.post(`${base}/production-access-requests`, { onSuccess: onClose, preserveScroll: true });
    };

    return (
        <FormDrawer
            title={`Request production access in ${region}`}
            subtitle={`Step ${step + 1} of 3 · ${steps[step]}`}
            onClose={onClose}
            onSubmit={submit}
            submitLabel={step < 2 ? 'Continue' : 'Send request'}
            submitting={form.processing}
            cancelLabel={step === 0 ? 'Cancel' : 'Back'}
            onCancel={step === 0 ? onClose : () => setStep(step - 1)}
        >
            {errors.region && <p className="m-0 text-xs text-bad">{errors.region}</p>}
            {step === 0 && <Readiness readiness={readiness} />}
            {step === 1 && (
                <>
                    <p className="m-0 text-ink-muted">
                        We filled this in from what {draft.workspace} already sends. Check it matches how you work.
                    </p>
                    <div className="flex flex-col gap-1.5">
                        <span className="text-ui font-semibold text-ink-muted">Mail type</span>
                        <Tabs
                            options={mailTypes}
                            value={form.data.mail_type}
                            onChange={(type) => form.setData('mail_type', type)}
                            fullWidth
                        />
                        <span className="text-xs text-ink-muted">Pick what most of your mail is.</span>
                    </div>
                    <Chips label="What you send" values={sends} onChange={setSends} />
                    <div className="flex flex-col gap-1.5">
                        <span className="text-ui font-semibold text-ink-muted">Where your addresses come from</span>
                        <RadioCards<AddressSource>
                            name="source"
                            value={source}
                            onChange={setSource}
                            options={[
                                { value: 'app', title: 'People sign up in my app' },
                                { value: 'double_opt_in', title: 'A signup form with double opt-in' },
                                { value: 'migrated', title: 'Moved from another provider' },
                            ]}
                        />
                    </div>
                    {source === 'migrated' && (
                        <Field
                            label="Which provider?"
                            placeholder="Mailchimp"
                            value={provider}
                            onChange={(event) => setProvider(event.target.value)}
                        />
                    )}
                    <div className="flex flex-col gap-1.5">
                        <div className="grid grid-cols-2 gap-3">
                            <Field
                                label="Emails per day"
                                inputMode="numeric"
                                className="tabular-nums"
                                value={perDay}
                                onChange={(event) => setPerDay(event.target.value)}
                            />
                            <Field
                                label="Peak per second"
                                inputMode="numeric"
                                className="tabular-nums"
                                value={perSecond}
                                onChange={(event) => setPerSecond(event.target.value)}
                            />
                        </div>
                        <span className="text-xs text-ink-muted">
                            {draft.contacts > 0 && Number(perDay.replace(/\D/g, '')) > draft.contacts * 10
                                ? `That’s far more than your ${draft.contacts.toLocaleString('en-US')} contacts. AWS looks for numbers that match your audience.`
                                : 'About what you expect in the first month.'}
                        </span>
                    </div>
                    <Field
                        label="Website"
                        type="url"
                        placeholder="https://acme.io"
                        value={form.data.website_url}
                        onChange={(event) => form.setData('website_url', event.target.value)}
                        error={errors.website_url}
                        hint="Checked: loads, matches your domain, has a privacy policy."
                    />
                    <Field
                        label="Contact for AWS’s questions"
                        type="email"
                        value={form.data.contact}
                        onChange={(event) => form.setData('contact', event.target.value)}
                        error={contactError}
                        hint={
                            isFreeMail(form.data.contact)
                                ? 'AWS sends its questions here. An address on your own domain looks more trustworthy to reviewers.'
                                : 'AWS sends its questions here. Answer them within a day.'
                        }
                    />
                </>
            )}
            {step === 2 && (
                <>
                    <p className="m-0 text-ui text-ink-muted">
                        This is what AWS will read. It’s written from your answers.
                    </p>
                    {draft.granted && (
                        <div className="flex items-start gap-2 rounded-xl border border-line bg-surface px-3 py-2.5 text-ui">
                            <Icon name="info" className="mt-0.5 size-4 flex-none text-info" />
                            <span>
                                Production access is already granted in{' '}
                                <code className="font-mono">{draft.granted}</code>. Your answer mentions it.
                            </span>
                        </div>
                    )}
                    <p className="m-0 text-xs text-ink-muted">
                        Ask for one region at a time. AWS reviews each one separately.
                    </p>
                    {editing ? (
                        <TextareaField
                            label="Your answer"
                            rows={14}
                            value={form.data.use_case}
                            onChange={(event) => form.setData('use_case', event.target.value)}
                            error={errors.use_case}
                        />
                    ) : (
                        <div className="relative max-h-[320px] overflow-auto rounded-xl border border-line bg-surface px-3.5 py-3 text-ui">
                            <Button
                                variant="secondary"
                                size="sm"
                                className="float-right ml-2"
                                onClick={() => setEditing(true)}
                            >
                                Edit
                            </Button>
                            {answerSections(form.data.use_case).map((section, index) => (
                                <div key={index} className="mb-2.5 last:mb-0">
                                    {section.heading && <h4 className="m-0 font-semibold">{section.heading}</h4>}
                                    <p className="m-0">{section.body}</p>
                                </div>
                            ))}
                            {errors.use_case && <p className="m-0 text-xs text-bad">{errors.use_case}</p>}
                        </div>
                    )}
                    {(
                        [
                            [
                                'follows_aws_policy',
                                'I only send to recipients who asked for my email, as the AWS Acceptable Use Policy requires.',
                            ],
                            [
                                'handles_bounces',
                                'I stop sending to addresses that bounce or complain. Sesame suppresses them automatically.',
                            ],
                        ] as const
                    ).map(([field, label]) => (
                        <CheckboxField
                            key={field}
                            label={label}
                            checked={form.data[field]}
                            onChange={(event) => form.setData(field, event.target.checked)}
                            error={errors[field]}
                        />
                    ))}
                </>
            )}
        </FormDrawer>
    );
}

function Readiness({ readiness }: { readiness: ReadinessCheck[] | undefined }) {
    const { base } = useWorkspace();
    const ready = readiness?.filter((check) => check.ready).length ?? 0;

    return (
        <>
            <p className="m-0 text-[13.5px] text-ink-muted">
                AWS reviews this by hand, usually within 24 hours. Accounts that are ready get approved faster, so check
                these first.
            </p>
            {readiness === undefined ? (
                <p className="m-0 text-ui text-ink-muted">Checking your domain, website and sending…</p>
            ) : (
                <>
                    <div className="flex items-center gap-3 text-ui">
                        <b>
                            {ready} of {readiness.length} ready
                        </b>
                        <ProgressBar
                            percent={(ready / Math.max(readiness.length, 1)) * 100}
                            size="sm"
                            tone="ok"
                            className="w-full max-w-[120px]"
                        />
                        <span className="ml-auto text-xs text-ink-muted">Checked just now</span>
                    </div>
                    <ul className="m-0 list-none overflow-hidden rounded-xl border border-line bg-surface p-0 shadow-card">
                        {readiness.map((check) => {
                            const copy = checkCopy(check, base);

                            return (
                                <li
                                    key={check.key}
                                    className={`flex items-start gap-2.5 border-b border-line px-3 py-2.5 last:border-b-0 ${check.ready ? '' : 'bg-warn-bg/30'}`}
                                >
                                    {check.ready ? (
                                        <span className="mt-px grid size-[18px] flex-none place-items-center rounded-full bg-ok-bg text-ok">
                                            <Icon name="check" className="size-3" />
                                        </span>
                                    ) : (
                                        <span className="mt-px grid size-[18px] flex-none place-items-center rounded-[5px] bg-warn-bg text-xs font-bold text-warn">
                                            !
                                        </span>
                                    )}
                                    <span className="min-w-0 flex-1">
                                        <span className="text-[13px] font-semibold">{copy.title}</span>
                                        {copy.detail && (
                                            <span className="text-[13px] text-ink-muted"> · {copy.detail}</span>
                                        )}
                                        {!check.ready && check.recommended && (
                                            <span className="ml-1.5 rounded bg-fill px-1.5 py-px text-[11px] font-semibold text-ink-muted">
                                                Recommended
                                            </span>
                                        )}
                                        {copy.reason && (
                                            <span className="block text-xs text-ink-muted">{copy.reason}</span>
                                        )}
                                    </span>
                                    {!check.ready && copy.fix && (
                                        <Link href={copy.fix} className="text-xs font-semibold text-accent">
                                            Fix
                                        </Link>
                                    )}
                                </li>
                            );
                        })}
                    </ul>
                    <p className="m-0 text-xs text-ink-muted">
                        You can send the request now, but open items are the usual reasons AWS asks for more detail.
                    </p>
                </>
            )}
        </>
    );
}

/** What a readiness item says, and where its fix is, ready or not. */
export function checkCopy(
    check: ReadinessCheck,
    base: string,
): { title: string; detail?: string; reason?: React.ReactNode; fix?: string } {
    const identity = check.identity_id ? `${base}/identities/${check.identity_id}` : `${base}/identities?add=address`;

    switch (check.key) {
        case 'domain':
            return {
                title: 'Sending domain verified',
                detail: check.detail,
                reason: check.ready
                    ? undefined
                    : 'AWS looks for a domain of your own, not just an address. Add and verify one in this region.',
                fix: identity,
            };
        case 'dkim':
            return {
                title: 'DKIM verified',
                reason: check.ready ? undefined : 'Publish the DKIM records shown on your domain’s page.',
                fix: identity,
            };
        case 'dmarc':
            return {
                title: 'DMARC record',
                reason: check.ready ? undefined : (
                    <>
                        AWS and mailbox providers look for one. Add a TXT record at{' '}
                        <code className="font-mono">{check.record ?? '_dmarc'}</code>.
                    </>
                ),
                fix: identity,
            };
        case 'mail_from':
            return {
                title: 'Custom MAIL FROM',
                reason: check.ready ? undefined : 'Bounces come back to your own domain, which aligns SPF.',
                fix: identity,
            };
        case 'website':
            return check.ready
                ? { title: `Website loads and matches ${check.detail}, links a privacy policy` }
                : {
                      title: 'Website',
                      detail: check.detail,
                      reason: {
                          unreachable: 'AWS checks that it loads. Sesame couldn’t open it.',
                          placeholder: 'It looks like a placeholder page. AWS wants to see your real site.',
                          other_domain: 'It sends visitors to another domain. AWS checks that it matches yours.',
                          no_privacy_policy: 'Sesame couldn’t find a privacy policy link. AWS looks for one.',
                      }[check.problem ?? 'unreachable'],
                  };
        case 'events':
            return check.ready
                ? { title: 'Bounce and complaint events arriving' }
                : {
                      title: 'Bounce and complaint events',
                      reason: 'Sesame hasn’t received any yet. Check event delivery for this region.',
                  };
        case 'suppression':
            return {
                title: 'Account suppression list on',
                reason: 'AWS stops sending to addresses that bounced or complained.',
            };
        case 'test_sends':
            return {
                title: 'Test sends in the sandbox',
                detail: check.detail,
                reason: check.ready
                    ? undefined
                    : 'Send a few to verified addresses first. AWS likes to see clean sending.',
                fix: `${base}/identities`,
            };
    }
}

function Chips({ label, values, onChange }: { label: string; values: string[]; onChange: (values: string[]) => void }) {
    const [adding, setAdding] = useState<string | null>(null);
    const add = () => {
        const value = adding?.trim();
        if (value && !values.includes(value)) {
            onChange([...values, value]);
        }
        setAdding(null);
    };

    return (
        <div className="flex flex-col gap-1.5">
            <span className="text-ui font-semibold text-ink-muted">{label}</span>
            <div className="flex flex-wrap gap-1.5">
                {values.map((value) => (
                    <span
                        key={value}
                        className="inline-flex h-7 items-center gap-1 rounded-full border border-line bg-surface pr-1.5 pl-2.5 text-ui"
                    >
                        {value}
                        <button
                            type="button"
                            aria-label={`Remove ${value}`}
                            onClick={() => onChange(values.filter((other) => other !== value))}
                            className="grid size-4 cursor-pointer place-items-center rounded-full text-ink-muted hover:bg-fill"
                        >
                            ×
                        </button>
                    </span>
                ))}
                {adding === null ? (
                    <button
                        type="button"
                        onClick={() => setAdding('')}
                        className="inline-flex h-7 cursor-pointer items-center rounded-full border border-dashed border-line bg-transparent px-2.5 text-ui text-ink-muted hover:bg-fill"
                    >
                        + Add
                    </button>
                ) : (
                    <input
                        autoFocus
                        aria-label="Add what you send"
                        value={adding}
                        onChange={(event) => setAdding(event.target.value)}
                        onBlur={add}
                        onKeyDown={(event) => {
                            if (event.key === 'Enter') {
                                event.preventDefault();
                                add();
                            }
                            if (event.key === 'Escape') {
                                event.stopPropagation();
                                setAdding(null);
                            }
                        }}
                        className="h-7 w-36 rounded-full border border-primary bg-surface px-2.5 text-ui outline-none"
                    />
                )}
            </div>
            <span className="text-xs text-ink-muted">From your templates and campaigns.</span>
        </div>
    );
}
