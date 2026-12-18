import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink, buttonClass } from '@/components/ui/Button';
import CopyField from '@/components/ui/CopyField';
import Field from '@/components/ui/Field';
import Notice from '@/components/ui/Notice';
import RegionStatus from '@/components/aws/RegionStatus';
import Select from '@/components/ui/Select';
import Step from '@/components/ui/Step';
import { Waiting } from '@/components/ui/primitives';
import AuthLayout from '@/layouts/AuthLayout';
import { regionGroup, regionName } from '@/lib/format';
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
    policy_url: string;
}

export default function Create({
    external_id,
    workload_account,
    methods,
    stack,
    connection,
    problem,
    regions,
    policy_url,
}: Props) {
    const { base } = useWorkspace();
    const awaitingStack =
        connection?.credential_mode === 'assume_role' && !connection.role_arn && connection.status === 'pending';
    const waiting = awaitingStack && !stack?.link_expired;
    const quickCreate = methods.assume_role && stack !== null;
    const [region, setRegion] = useState(stack?.region ?? '');
    const launchUrl = stack?.links.find((link) => link.region === region)?.launch_url;
    const onlyKeys = methods.static && !methods.assume_role && !methods.workload;

    const form = useForm({
        method:
            connection?.credential_mode ??
            ((methods.workload ? 'workload' : onlyKeys ? 'static' : 'assume_role') as Method),
        role_arn: connection?.role_arn ?? '',
        access_key_id: connection?.access_key_id ?? '',
        secret_access_key: '',
    });
    const [open, setOpen] = useState<Method | null>(() => {
        if (connection && !awaitingStack && methods[connection.credential_mode]) {
            return connection.credential_mode;
        }
        if (methods.workload) {
            return 'workload';
        }
        if (onlyKeys) {
            return 'static';
        }
        return quickCreate || !methods.assume_role ? null : 'assume_role';
    });

    const testing = connection?.status === 'pending' && !awaitingStack && !form.processing;
    // Show the "Connected" summary only after watching a pending stack/test finish, not when revisiting to replace a ready connection.
    const [watching, setWatching] = useState(testing || waiting);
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
        setWatching(true);
        window.open(launchUrl, '_blank', 'noopener');
        router.post(`${base}/aws-connections/stacks`, { region }, { preserveScroll: true });
    };
    const startOver = () => router.delete(`${base}/aws-connections/stacks`, { preserveScroll: true });
    const submit = (event: React.FormEvent) => {
        event.preventDefault();
        setWatching(true);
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
                    <div className="flex items-center gap-2.5 border-b border-line pb-3.5 text-sm">
                        <span className="grid size-[26px] place-items-center rounded-full bg-ok-bg text-ok">✓</span>
                        <b>Connected</b>
                        {connection.account_id && (
                            <span className="font-mono text-ui text-ink-soft">
                                · AWS account {connection.account_id.replace(/(\d{4})(?=\d)/g, '$1 ')}
                            </span>
                        )}
                    </div>
                    <p className="mt-3.5 mb-2 text-ui font-semibold text-ink-muted">
                        {regions.length > 0
                            ? 'Sesame found these SES regions in the account'
                            : 'Finding your SES regions…'}
                    </p>
                    <div className="flex flex-col gap-2">
                        {regions.map((region) => (
                            <div
                                key={region.id}
                                className="grid grid-cols-[110px_1fr] items-start gap-x-2 rounded-control border border-line px-3 py-2.5"
                            >
                                <code className="font-mono text-ui">{region.region}</code>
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
                <p className="m-0 mt-3 text-ui text-ink-soft">
                    Next, on your Overview, you choose a plan and add a domain to send from.
                </p>
                <div className="mt-3 flex justify-end">
                    <ButtonLink href={`${base}/overview`}>Continue →</ButtonLink>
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
                {methods.workload && !waiting && (
                    <Disclosure
                        open={open === 'workload'}
                        onToggle={() => toggle('workload')}
                        title="Use this server’s own AWS credentials"
                        hint="if it already runs with an AWS role"
                    >
                        <p className="m-0 text-ui text-ink-soft">
                            Sesame sends with the credentials this server runs with
                            {workload_account && <> (account {workload_account})</>}, so there’s nothing to create.
                        </p>
                        {connectButton}
                    </Disclosure>
                )}

                {quickCreate && (
                    <div className="rounded-xl border border-line bg-surface p-[18px]">
                        {waiting ? (
                            <Waiting title="Create the stack in the AWS console. This page updates by itself.">
                                <div className="mt-1.5 flex flex-wrap gap-x-4 gap-y-1 text-ui font-semibold">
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
                                <p className="mt-1.5 mb-0 text-xs text-ink-muted">
                                    A failed stack removes what it made by itself. Starting over gives you a new link
                                    and a new stack name, and you can delete the failed one in the console.
                                </p>
                            </Waiting>
                        ) : (
                            <>
                                {stack.link_expired && (
                                    <Notice tone="bad" className="mb-3.5 text-ui text-ink">
                                        <b>This link has expired.</b>{' '}
                                        <span className="text-ink-soft">Start again from Sesame.</span>
                                    </Notice>
                                )}
                                <div className="mb-3.5">
                                    <Select
                                        label="Region you send from"
                                        searchable
                                        searchPlaceholder="Search AWS regions…"
                                        value={region}
                                        onChange={setRegion}
                                        hint="Sesame sends from here first. You can add regions later."
                                        options={stack.links.map((link) => ({
                                            value: link.region,
                                            label: regionName(link.region),
                                            detail: link.region,
                                            group: regionGroup(link.region),
                                        }))}
                                    />
                                </div>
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
                        <ol className="m-0 mt-4 flex list-none flex-col gap-2.5 border-t border-line p-0 pt-4 text-ui">
                            <Step number={1}>
                                Sign in to AWS if it asks, and leave the console in the region it opens in.
                            </Step>
                            <Step number={2}>
                                Tick <b>I acknowledge that AWS CloudFormation might create IAM resources</b>.
                            </Step>
                            <Step number={3}>
                                Press <b>Create stack</b>.
                            </Step>
                        </ol>
                        {!waiting && (
                            <Notice tone="neutral" className="mt-3.5 py-2 text-ui text-ink-soft">
                                <span className="text-ok">✓</span> Nothing to copy back here: Sesame notices by itself
                                when the stack is ready.
                            </Notice>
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
                        <p className="m-0 text-ui text-ink-soft">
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
                        title={onlyKeys ? 'Create an access key in AWS CloudShell' : 'Use access keys instead'}
                        hint="an IAM user’s key pair"
                    >
                        <p className="m-0 text-ui text-ink-soft">
                            Open{' '}
                            <a
                                href="https://console.aws.amazon.com/cloudshell/home"
                                target="_blank"
                                rel="noopener"
                                className="font-semibold text-ink underline"
                            >
                                AWS CloudShell ↗
                            </a>{' '}
                            and run this. It makes a <code className="font-mono">sesame</code> IAM user with only the
                            permissions Sesame needs, and prints its key.
                        </p>
                        <CopyField value={cloudShellScript(policy_url)} />
                        <Field
                            label="Paste the line it prints"
                            mono
                            autoComplete="off"
                            placeholder="AKIA…:…"
                            onChange={(event) => {
                                const [id, secret] = event.target.value.trim().split(':');
                                if (id && secret) {
                                    form.setData({ ...form.data, access_key_id: id, secret_access_key: secret });
                                }
                            }}
                        />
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
                        <div className="flex items-center justify-between gap-2.5 text-ui">
                            <span>Attach the Sesame policy to an IAM user.</span>
                            <a href="/aws/iam-policy.json" className="font-semibold text-ink underline">
                                Download the policy
                            </a>
                        </div>
                        <Notice tone="neutral" className="py-2 text-ui text-ink-soft">
                            <span className="text-warn">⚠</span> A role is safer: keys don’t expire and are stored
                            encrypted in Sesame. You can switch to a role later in Settings.
                        </Notice>
                        {connectButton}
                    </Disclosure>
                )}

                {form.errors.method && <span className="text-xs text-bad">{form.errors.method}</span>}

                <p className="m-0 mt-1 text-ui text-ink-soft">
                    Sesame finds the SES regions in your account by itself. Once connected, you land on your Overview,
                    where adding a domain is the next step.
                </p>

                <div className="flex items-center justify-between gap-2">
                    <ButtonLink href={`${base}/overview`} variant="secondary">
                        Skip for now
                    </ButtonLink>
                </div>
            </form>
        </AuthLayout>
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
            className={`flex cursor-pointer items-center gap-1.5 border-0 bg-transparent p-0 text-left text-ui font-semibold ${open ? 'text-ink' : 'text-ink-soft'}`}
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
        <Notice tone="bad" className="items-start text-ink">
            <div className="flex gap-2.5">
                <span className="text-bad">⚠</span>
                <div>
                    <p className="m-0 font-semibold">{problem.title}</p>
                    <p className="mt-0.5 mb-0 text-ink-soft">{problem.detail}</p>
                    {problem.code && <p className="mt-1.5 mb-0 font-mono text-xs text-ink-muted">{problem.code}</p>}
                </div>
            </div>
        </Notice>
    );
}

// cloudShellScript creates (or reuses) a sesame IAM user with Sesame's policy and prints a new key as id:secret.
function cloudShellScript(policyUrl: string) {
    return [
        `curl -fsSL ${policyUrl} -o sesame-policy.json`,
        'aws iam get-user --user-name sesame >/dev/null 2>&1 || aws iam create-user --user-name sesame >/dev/null',
        'aws iam put-user-policy --user-name sesame --policy-name Sesame --policy-document file://sesame-policy.json',
        "aws iam create-access-key --user-name sesame --query 'AccessKey.[AccessKeyId,SecretAccessKey]' --output text | tr '\\t' ':'",
    ].join(' && ');
}
