import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import CopyField from '@/components/CopyField';
import Icon from '@/components/Icon';
import PageHeader from '@/components/PageHeader';
import type { DnsRecord } from '@/components/RecordTable';
import ReceivingRecords from '@/components/ReceivingRecords';
import AppLayout from '@/layouts/AppLayout';
import { clock } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { ConversationMessage, Identity, Inbox } from '@/types';

interface Props {
    inbox: Inbox;
    address: string;
    receiving_address: string;
    receiving: { id: string; name: string; status: Identity['status']; records: DnsRecord[] } | null;
    receiving_error: string | null;
    direct: boolean;
    inbound_mx: DnsRecord | null;
    first_email: ConversationMessage | null;
}

type StepKey = 'mx' | 'records' | 'forward' | 'confirm' | 'test';

export default function Show({
    inbox,
    address,
    receiving_address,
    receiving,
    receiving_error,
    direct,
    inbound_mx,
    first_email,
}: Props) {
    const { base } = useWorkspace();
    const path = `${base}/inboxes/${inbox.id}`;
    const domain = address.split('@')[1];
    const done: Record<StepKey, boolean> = {
        mx: inbound_mx?.status === 'verified' || first_email !== null,
        records: receiving?.status === 'verified',
        forward: inbox.forward_set_up_at !== null || first_email !== null,
        confirm: inbox.forward_confirmed_at !== null || first_email !== null,
        test: first_email !== null,
    };
    const steps: StepKey[] = direct
        ? ['mx', 'test']
        : [
              ...(done.records ? [] : (['records'] as const)),
              ...(inbox.forwarded ? (['forward', 'confirm'] as const) : []),
              'test',
          ];
    const current = steps.find((step) => !done[step]);

    usePollWhile(current !== undefined, 4000, ['inbox', 'receiving', 'receiving_error', 'inbound_mx', 'first_email']);

    return (
        <AppLayout title={`Set up ${inbox.name}`} parent={{ label: 'Inbox', href: `${base}/inboxes` }}>
            <PageHeader title={`Set up ${inbox.name}`} description={address} />

            {receiving_error !== null && (
                <div className="mb-3 flex max-w-[680px] items-center gap-3 rounded-lg bg-bad-bg px-3.5 py-3 text-[13px]">
                    <span>
                        <b className="block">Sesame couldn’t set up receiving in your AWS account.</b>
                        {receiving_error}
                    </span>
                    <Button
                        variant="secondary"
                        className="ml-auto shrink-0"
                        onClick={() => router.post(`${path}/receiving`, {}, { preserveScroll: true })}
                    >
                        Try again
                    </Button>
                </div>
            )}

            <section className="max-w-[680px] overflow-hidden rounded-card border border-line bg-surface shadow-card">
                {steps.map((step, index) => {
                    const state = done[step] ? 'done' : step === current ? 'current' : 'later';

                    return (
                        <div key={step} className="border-b border-line last:border-b-0">
                            {step === 'mx' && (
                                <Step number={index + 1} state={state} title={`Point ${domain}’s email at Sesame`}>
                                    <p className="mt-0.5 mb-2.5 text-[13px] text-ink-muted">
                                        Add this record where you manage {domain}, and remove any other MX records
                                        there. From then on, every email to an address @{domain} comes to Sesame.
                                    </p>
                                    {inbound_mx && <ReceivingRecords records={[inbound_mx]} />}
                                    <p className="mt-2.5 mb-0 text-[13px] text-ink-muted">
                                        We check every few seconds while this page is open.
                                    </p>
                                </Step>
                            )}
                            {step === 'records' && (
                                <Step number={index + 1} state={state} title={`Point ${receiving?.name} at Sesame`}>
                                    <p className="mt-0.5 mb-2.5 text-[13px] text-ink-muted">
                                        Add these records where you manage {address.split('@')[1]}. They only touch{' '}
                                        {receiving?.name}, so your normal email keeps working.
                                    </p>
                                    {receiving && <ReceivingRecords records={receiving.records} />}
                                    <div className="mt-3 flex items-center gap-2.5">
                                        <Button
                                            variant="secondary"
                                            onClick={() =>
                                                router.post(
                                                    `${base}/identities/${receiving?.id}/dns-checks`,
                                                    {},
                                                    { preserveScroll: true },
                                                )
                                            }
                                        >
                                            Check now
                                        </Button>
                                        <span className="text-[13px] text-ink-muted">
                                            We check automatically, usually within a few minutes.
                                        </span>
                                    </div>
                                </Step>
                            )}
                            {step === 'forward' && (
                                <Step
                                    number={index + 1}
                                    state={state}
                                    title="Forward your email to Sesame"
                                    summary={
                                        <>
                                            Forwarding to <code className="font-mono">{receiving_address}</code>{' '}
                                            <button
                                                type="button"
                                                onClick={() => router.delete(`${path}/forward`)}
                                                className="ml-1.5 cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                                            >
                                                Edit
                                            </button>
                                        </>
                                    }
                                >
                                    <Forward address={address} receivingAddress={receiving_address} path={path} />
                                </Step>
                            )}
                            {step === 'confirm' && (
                                <Step
                                    number={index + 1}
                                    state={state}
                                    title={done.confirm ? 'Confirmed' : 'Confirm the forward'}
                                    summary="Your current email is forwarding"
                                >
                                    <Confirm inbox={inbox} path={path} />
                                </Step>
                            )}
                            {step === 'test' && (
                                <Step number={index + 1} state={state} title="Send a test" keepOpen>
                                    {first_email ? (
                                        <FirstEmail message={first_email} path={path} />
                                    ) : (
                                        <>
                                            <p className="mt-0.5 mb-2.5 text-[13px] text-ink-muted">
                                                Write to {inbox.forwarded || direct ? address : receiving_address} from
                                                any email address.
                                            </p>
                                            <Waiting title="Waiting for your test email…">
                                                It shows up here as soon as it arrives.
                                            </Waiting>
                                        </>
                                    )}
                                </Step>
                            )}
                        </div>
                    );
                })}
            </section>
            <p className="mx-1 mt-2.5 mb-0 text-xs text-ink-muted">
                Emails up to 40 MB. Spam goes to the Spam view; emails with viruses are blocked.{' '}
                <Link href={`${path}/edit`} className="font-semibold text-ink-muted">
                    Change how email arrives
                </Link>
            </p>
        </AppLayout>
    );
}

function Step({
    number,
    state,
    title,
    summary,
    keepOpen = false,
    children,
}: {
    number: number;
    state: 'done' | 'current' | 'later';
    title: string;
    summary?: React.ReactNode;
    keepOpen?: boolean;
    children: React.ReactNode;
}) {
    const badge = {
        done: 'bg-ok-bg text-ok',
        current: 'bg-primary text-primary-ink',
        later: 'border border-line text-ink-muted',
    }[state];
    const open = state === 'current' || (state === 'done' && keepOpen);

    return (
        <div className="flex gap-3 px-4 py-3.5">
            <span className={`grid size-6 flex-none place-items-center rounded-full text-xs font-bold ${badge}`}>
                {state === 'done' ? <Icon name="check" className="size-3.5" /> : number}
            </span>
            <div className="min-w-0 flex-1">
                <div className="flex min-h-6 items-center gap-3">
                    <b className={`font-semibold ${state === 'later' ? 'text-ink-muted' : ''}`}>{title}</b>
                    {state === 'done' && summary && !keepOpen && (
                        <span className="ml-auto text-right text-[13px] text-ink-muted">{summary}</span>
                    )}
                </div>
                {open && children}
            </div>
        </div>
    );
}

function Forward({ address, receivingAddress, path }: { address: string; receivingAddress: string; path: string }) {
    const [helping, setHelping] = useState(false);

    return (
        <>
            <p className="mt-0.5 mb-2.5 text-[13px] text-ink-muted">In your current email, forward {address} to:</p>
            <div className="rounded-[12px] bg-primary/15 px-3.5 py-3 text-lg">
                <CopyField value={receivingAddress} />
            </div>
            <p className="my-2.5 flex items-center gap-1.5 text-[13px] text-ink-muted">
                <Icon name="check" className="size-3.5 text-ok" />
                Your emails stay where they are; Sesame gets a copy.
            </p>
            <div className="flex flex-wrap items-center gap-3">
                <Button onClick={() => router.post(`${path}/forward`)}>I’ve set up the forward</Button>
                <button
                    type="button"
                    onClick={() => setHelping(!helping)}
                    className="cursor-pointer border-0 bg-transparent p-0 text-[13px] font-semibold text-ink underline"
                >
                    How do I forward?
                </button>
            </div>
            {helping && (
                <ul className="mt-3 mb-0 flex flex-col gap-1.5 pl-4 text-[13px] text-ink-muted">
                    <li>
                        <b className="text-ink">Gmail or Google Workspace:</b> Settings, See all settings, Forwarding
                        and POP/IMAP, Add a forwarding address.
                    </li>
                    <li>
                        <b className="text-ink">Outlook or Microsoft 365:</b> Settings, Mail, Forwarding, Enable
                        forwarding.
                    </li>
                    <li>
                        <b className="text-ink">Anything else:</b> look for forwarding, or a rule that redirects every
                        email to another address.
                    </li>
                </ul>
            )}
        </>
    );
}

function Confirm({ inbox, path }: { inbox: Inbox; path: string }) {
    const confirm = () => router.post(`${path}/forward-confirmation`);
    const captured = inbox.forward_code !== null || inbox.forward_link !== null;

    return (
        <>
            <p className="mt-0.5 mb-2.5 text-[13px] text-ink-muted">
                Your current email may send a confirmation to Sesame before it starts forwarding.
                {captured && ' Yours just did.'}
            </p>
            {captured ? (
                <div className="flex flex-col gap-3 rounded-[12px] border border-line bg-subtle p-3.5">
                    <span className="flex items-center gap-2 font-semibold">
                        <Icon name="inbox" className="size-4 text-ok" />
                        Your email provider sent a confirmation
                    </span>
                    {inbox.forward_code && (
                        <div className="flex flex-col gap-1.5">
                            <span className="text-xs font-semibold text-ink-muted">Confirmation code</span>
                            <span className="flex items-center gap-2">
                                <code className="rounded-[10px] border border-line bg-surface px-3.5 py-2 font-mono text-2xl font-bold tracking-[.2em]">
                                    {inbox.forward_code}
                                </code>
                                <span className="w-24">
                                    <CopyField value={inbox.forward_code} masked={false} />
                                </span>
                            </span>
                        </div>
                    )}
                    {inbox.forward_link && (
                        <div className="flex flex-wrap items-center gap-2.5 border-t border-line pt-3">
                            <a
                                href={inbox.forward_link}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="inline-flex h-9 items-center rounded-control bg-primary px-3.5 text-[13.5px] font-semibold text-primary-ink no-underline shadow-button"
                            >
                                Open confirmation link
                            </a>
                            <span className="text-[13px] text-ink-muted">Opens in a new tab, then come back here.</span>
                        </div>
                    )}
                    <span>
                        <Button variant="secondary" onClick={confirm}>
                            I’ve confirmed it
                        </Button>
                    </span>
                </div>
            ) : (
                <Waiting title="Waiting for an email from your current email…">
                    Some email services send a confirmation first. It shows up here as soon as it arrives, usually
                    within a minute.
                </Waiting>
            )}
            <p className="mt-2.5 mb-0 text-[13px] text-ink-muted">
                Not all providers do this; if yours doesn’t, skip this step.{' '}
                <button
                    type="button"
                    onClick={confirm}
                    className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink"
                >
                    Skip
                </button>
            </p>
        </>
    );
}

function Waiting({ title, children }: { title: string; children: React.ReactNode }) {
    return (
        <div className="flex gap-2.5 rounded-[12px] border border-dashed border-field bg-subtle px-3.5 py-3">
            <span className="mt-0.5 size-4 flex-none animate-spin rounded-full border-2 border-field border-t-primary" />
            <span>
                <b className="block font-semibold">{title}</b>
                <small className="block text-[13px] text-ink-muted">{children}</small>
            </span>
        </div>
    );
}

function FirstEmail({ message, path }: { message: ConversationMessage; path: string }) {
    const { base } = useWorkspace();

    return (
        <div className="mt-2 flex flex-col gap-3">
            <b className="flex items-center gap-2 text-base">
                <span className="grid size-5 place-items-center rounded-full bg-ok text-page">
                    <Icon name="check" className="size-3" />
                </span>
                It works. Your first email arrived.
            </b>
            <div className="rounded-[12px] border border-line bg-subtle px-3.5 py-3">
                <div className="flex items-center gap-2 text-[13px]">
                    <b>{message.from_name ?? message.from_email}</b>
                    {message.from_name && <span className="text-ink-muted">{message.from_email}</span>}
                    <code className="ml-auto font-mono text-xs text-ink-muted">{clock(message.created_at)}</code>
                </div>
                <b className="mt-1 block text-[13px]">{message.subject}</b>
                <p className="m-0 truncate text-[13px] text-ink-muted">{message.text}</p>
            </div>
            <div className="flex gap-2">
                <ButtonLink href={`${base}/inboxes`}>Go to inbox</ButtonLink>
                <ButtonLink href={`${path}/edit`} variant="secondary">
                    Inbox settings
                </ButtonLink>
            </div>
        </div>
    );
}
