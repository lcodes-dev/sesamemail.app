import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink, buttonClass } from '@/components/Button';
import CopyField from '@/components/CopyField';
import Field from '@/components/Field';
import RegionStatus from '@/components/RegionStatus';
import AuthLayout from '@/layouts/AuthLayout';
import { regionName } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { AwsConnection, ConnectionRegion } from '@/types';

type Method = AwsConnection['credential_mode'];

interface Props {
    external_id: string;
    workload_account: string | null;
    methods: Record<Method, boolean>;
    stack: { links: { region: string; launch_url: string }[]; region: string; link_expired: boolean } | null;
    connection: AwsConnection | null;
    problem: { title: string; detail: string; code: string | null } | null;
    regions: ConnectionRegion[];
}

export default function Create({ external_id, workload_account, methods, stack, connection, problem, regions }: Props) {
    const { base } = useWorkspace();
    const awaitingStack =
        connection?.credential_mode === 'assume_role' && !connection.role_arn && connection.status === 'pending';
    const waiting = awaitingStack && !stack?.link_expired;
    const quickCreate = methods.assume_role && stack !== null;
    const [region, setRegion] = useState(stack?.region ?? '');
    const launchUrl = stack?.links.find((link) => link.region === region)?.launch_url;

    const form = useForm({
        method: connection?.credential_mode ?? ('assume_role' as Method),
        role_arn: connection?.role_arn ?? '',
        access_key_id: connection?.access_key_id ?? '',
        secret_access_key: '',
    });
    const [open, setOpen] = useState<Method | null>(() => {
        if (connection && !awaitingStack && methods[connection.credential_mode]) {
            return connection.credential_mode;
        }
        return quickCreate || !methods.assume_role ? null : 'assume_role';
    });

    const testing = connection?.status === 'pending' && !awaitingStack && !form.processing;
    const [watching] = useState(testing || waiting);
    const connected = watching && connection?.status === 'ready';
    usePollWhile(testing || waiting || (connected && regions.length === 0), waiting ? 3000 : 1500, [
        'connection',
        'problem',
        'stack',
        'regions',
    ]);

    const toggle = (method: Method) => {
        setOpen(open === method ? null : method);
        form.setData('method', method);
        form.clearErrors();
    };
    const launch = () => {
        window.open(launchUrl, '_blank', 'noopener');
        router.post(`${base}/aws-connections/stacks`, { region }, { preserveScroll: true });
    };
    const startOver = () => router.delete(`${base}/aws-connections/stacks`, { preserveScroll: true });
    const submit = (event: React.FormEvent) => {
        event.preventDefault();
        form.post(`${base}/aws-connections`);
    };
    const connectButton = (
        <>
            {problem && <Problem problem={problem} />}
            <div className="flex justify-end">
                <Button type="submit" disabled={form.processing || testing}>
                    {testing ? 'Testing connection…' : problem ? 'Try again' : 'Connect'}
                </Button>
            </div>
        </>
    );

    if (connected && connection) {
        return (
            <AuthLayout
                title="Connect your AWS account"
                lead="Sesame sends through Amazon SES in your own AWS account, and AWS bills you directly for what you send."
                wide
            >
                <div className="rounded-xl border border-line bg-surface p-[18px]">
                    <div className="flex items-center gap-2.5 border-b border-line pb-3.5 text-[14px]">
                        <span className="grid size-[26px] place-items-center rounded-full bg-ok-bg text-ok">✓</span>
                        <b>Connected</b>
                        {connection.account_id && (
                            <span className="font-mono text-[13px] text-ink-soft">
                                · AWS account {connection.account_id.replace(/(\d{4})(?=\d)/g, '$1 ')}
                            </span>
                        )}
                    </div>
                    <p className="mt-3.5 mb-2 text-[12.5px] font-semibold text-ink-muted">
                        {regions.length > 0
                            ? 'Sesame found these SES regions in the account'
                            : 'Finding your SES regions…'}
                    </p>
                    <div className="flex flex-col gap-2">
                        {regions.map((region) => (
                            <div
                                key={region.id}
                                className="grid grid-cols-[110px_1fr] items-start gap-x-2 rounded-[10px] border border-line px-3 py-2.5"
                            >
                                <code className="font-mono text-[13px]">{region.region}</code>
                                <span>
                                    <RegionStatus status={region.status} />
                                    {region.status === 'sandbox' && (
                                        <span className="mt-1 block text-xs text-ink-muted">
                                            AWS’s own sandbox: 200 emails a day until you request production access.
                                        </span>
                                    )}
                                </span>
                            </div>
                        ))}
                    </div>
                </div>
                <p className="m-0 mt-3 text-[13px] text-ink-soft">
                    Next, on your Overview, you choose a plan and add a domain to send from.
                </p>
                <div className="mt-3 flex justify-end">
                    <ButtonLink href={base}>Continue →</ButtonLink>
                </div>
            </AuthLayout>
        );
    }

    return (
        <AuthLayout
            title="Connect your AWS account"
            lead="Sesame sends through Amazon SES in your own AWS account, and AWS bills you directly for what you send."
            wide
        >
            <form className="flex flex-col gap-3" onSubmit={submit}>
                {quickCreate && (
                    <div className="rounded-xl border border-line bg-surface p-[18px]">
                        {waiting ? (
                            <>
                                <div className="flex items-center gap-2.5 text-[14px] font-semibold">
                                    <span className="size-4 shrink-0 animate-spin rounded-full border-2 border-line border-t-ink" />
                                    Create the stack in the AWS console. This page updates by itself.
                                </div>
                                <div className="mt-2 ml-[26px] flex flex-wrap gap-x-4 gap-y-1 text-[12.5px] font-semibold">
                                    <a
                                        href={launchUrl}
                                        target="_blank"
                                        rel="noopener"
                                        className="text-ink-soft underline"
                                    >
                                        Open the AWS console again ↗
                                    </a>
                                    <button
                                        type="button"
                                        onClick={startOver}
                                        className="cursor-pointer border-0 bg-transparent p-0 text-ink-soft underline"
                                    >
                                        The stack failed? Start over
                                    </button>
                                </div>
                                <p className="mt-1.5 mb-0 ml-[26px] text-xs text-ink-muted">
                                    A failed stack removes what it made by itself. Starting over gives you a new link
                                    and a new stack name, and you can delete the failed one in the console.
                                </p>
                            </>
                        ) : (
                            <>
                                {stack.link_expired && (
                                    <div
                                        role="alert"
                                        className="mb-3.5 rounded-[10px] bg-bad-bg px-3 py-2.5 text-[13.5px]"
                                    >
                                        <b>This link has expired.</b>{' '}
                                        <span className="text-ink-soft">Start again from Sesame.</span>
                                    </div>
                                )}
                                <label className="mb-3.5 flex flex-col gap-1.5">
                                    <span className="text-[12.5px] font-semibold text-ink-muted">
                                        Region you send from
                                    </span>
                                    <select
                                        value={region}
                                        onChange={(event) => setRegion(event.target.value)}
                                        className="h-10 cursor-pointer rounded-lg border border-line bg-surface px-2.5 text-base outline-none focus:border-primary sm:text-sm"
                                    >
                                        {stack.links.map((link) => (
                                            <option key={link.region} value={link.region}>
                                                {regionName(link.region)} · {link.region}
                                            </option>
                                        ))}
                                    </select>
                                    <span className="text-xs text-ink-muted">
                                        The stack is created here, and Sesame sends from here first. You can add regions
                                        later.
                                    </span>
                                </label>
                                <Button
                                    type="button"
                                    variant={open === 'assume_role' ? 'secondary' : 'primary'}
                                    onClick={launch}
                                >
                                    Open the AWS console ↗
                                </Button>
                                <p className="mt-2 mb-0 text-xs text-ink-muted">
                                    {stack.link_expired
                                        ? 'Makes a fresh link and opens it in a new tab.'
                                        : 'Opens a prefilled CloudFormation page in a new tab.'}
                                </p>
                            </>
                        )}
                        <ol className="m-0 mt-4 flex list-none flex-col gap-2.5 border-t border-line p-0 pt-4 text-[13.5px]">
                            <Step n={1}>
                                Sign in to AWS if it asks, and leave the console in the region it opens in.
                            </Step>
                            <Step n={2}>
                                Tick <b>I acknowledge that AWS CloudFormation might create IAM resources</b>.
                            </Step>
                            <Step n={3}>
                                Press <b>Create stack</b>.
                            </Step>
                        </ol>
                        {!waiting && (
                            <p className="mt-3.5 mb-0 rounded-[9px] bg-fill px-3 py-2 text-[12.5px] text-ink-soft">
                                <span className="text-ok">✓</span> Nothing to copy back here: Sesame notices by itself
                                when the stack is ready.
                            </p>
                        )}
                    </div>
                )}

                {problem && open === null && <Problem problem={problem} />}

                {methods.assume_role && (
                    <Disclosure
                        open={open === 'assume_role'}
                        onToggle={() => toggle('assume_role')}
                        title={quickCreate ? 'Paste the Role ARN instead' : 'Create the role with CloudFormation'}
                        hint={quickCreate ? 'if you already created the stack' : 'then paste its Role ARN'}
                    >
                        <p className="m-0 text-[13px] text-ink-soft">
                            The stack creates a role that trusts this server, with this external ID:
                        </p>
                        <div className="flex flex-wrap items-center gap-2">
                            <div className="min-w-[240px] flex-1">
                                <CopyField value={external_id} />
                            </div>
                            <a
                                href={`/aws/cloudformation.yaml?external_id=${encodeURIComponent(external_id)}`}
                                className={buttonClass('secondary')}
                            >
                                Download the template
                            </a>
                        </div>
                        <Field
                            label="Role ARN"
                            mono
                            placeholder="arn:aws:iam::123456789012:role/SesameAccess"
                            hint={
                                <>
                                    In the AWS console, open the stack’s <b>Outputs</b> tab and copy <b>RoleArn</b>.
                                </>
                            }
                            value={form.data.role_arn}
                            onChange={(event) => form.setData('role_arn', event.target.value)}
                            error={form.errors.role_arn}
                        />
                        {connectButton}
                    </Disclosure>
                )}

                {methods.static && !waiting && (
                    <Disclosure
                        open={open === 'static'}
                        onToggle={() => toggle('static')}
                        title="Use access keys instead"
                        hint="an IAM user’s key pair"
                    >
                        <div className="grid gap-3 sm:grid-cols-2">
                            <Field
                                label="Access key ID"
                                mono
                                autoComplete="off"
                                value={form.data.access_key_id}
                                onChange={(event) => form.setData('access_key_id', event.target.value)}
                                error={form.errors.access_key_id}
                            />
                            <Field
                                label="Secret access key"
                                type="password"
                                autoComplete="off"
                                value={form.data.secret_access_key}
                                onChange={(event) => form.setData('secret_access_key', event.target.value)}
                                error={form.errors.secret_access_key}
                            />
                        </div>
                        <div className="flex items-center justify-between gap-2.5 text-[13px]">
                            <span>Attach the Sesame policy to an IAM user.</span>
                            <a href="/aws/iam-policy.json" className="font-semibold text-ink underline">
                                Download the policy
                            </a>
                        </div>
                        <p className="m-0 rounded-[9px] bg-fill px-3 py-2 text-[12.5px] text-ink-soft">
                            <span className="text-warn">⚠</span> A role is safer: keys don’t expire and are stored
                            encrypted in Sesame. You can switch to a role later in Settings.
                        </p>
                        {connectButton}
                    </Disclosure>
                )}

                {methods.workload && !waiting && (
                    <Disclosure
                        open={open === 'workload'}
                        onToggle={() => toggle('workload')}
                        title="Use this server’s own AWS credentials"
                        hint="if it already runs with an AWS role"
                    >
                        <p className="m-0 text-[13px] text-ink-soft">
                            Sesame sends with the credentials this server runs with
                            {workload_account && <> (account {workload_account})</>}, so there’s nothing to create.
                        </p>
                        {connectButton}
                    </Disclosure>
                )}

                {form.errors.method && <span className="text-xs text-bad">{form.errors.method}</span>}

                <p className="m-0 mt-1 text-[13px] text-ink-soft">
                    Sesame finds the SES regions in your account by itself. Once connected, you land on your Overview,
                    where adding a domain is the next step.
                </p>

                <div className="flex items-center justify-between gap-2">
                    <ButtonLink href={base} variant="secondary">
                        Skip for now
                    </ButtonLink>
                </div>
            </form>
        </AuthLayout>
    );
}

function Step({ n, children }: { n: number; children: React.ReactNode }) {
    return (
        <li className="flex items-start gap-2.5">
            <span className="grid size-5 shrink-0 place-items-center rounded-full bg-fill text-[11.5px] font-bold text-ink-soft">
                {n}
            </span>
            <span>{children}</span>
        </li>
    );
}

interface DisclosureProps {
    open: boolean;
    onToggle: () => void;
    title: string;
    hint: string;
    children: React.ReactNode;
}

function Disclosure({ open, onToggle, title, hint, children }: DisclosureProps) {
    const heading = (
        <button
            type="button"
            aria-expanded={open}
            onClick={onToggle}
            className={`flex cursor-pointer items-center gap-1.5 border-0 bg-transparent p-0 text-left text-[13px] font-semibold ${open ? 'text-ink' : 'text-ink-soft'}`}
        >
            <span className="w-3 text-ink-muted">{open ? '▾' : '›'}</span>
            {title} <span className="font-normal text-ink-muted">· {hint}</span>
        </button>
    );

    if (!open) {
        return heading;
    }

    return (
        <div className="flex flex-col gap-3.5 rounded-xl border border-ink bg-surface px-[18px] pt-3.5 pb-[18px] shadow-[0_0_0_1px_var(--color-ink)]">
            {heading}
            {children}
        </div>
    );
}

function Problem({ problem }: { problem: NonNullable<Props['problem']> }) {
    return (
        <div role="alert" className="flex gap-2.5 rounded-[10px] bg-bad-bg px-3.5 py-3 text-[13px]">
            <span className="text-bad">⚠</span>
            <div>
                <p className="m-0 font-semibold">{problem.title}</p>
                <p className="mt-0.5 mb-0 text-ink-soft">{problem.detail}</p>
                {problem.code && <p className="mt-1.5 mb-0 font-mono text-xs text-ink-muted">{problem.code}</p>}
            </div>
        </div>
    );
}
