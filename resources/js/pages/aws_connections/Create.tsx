import { router, useForm } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import Button, { ButtonLink, buttonClass } from '@/components/Button';
import CopyField from '@/components/CopyField';
import Field from '@/components/Field';
import Tabs from '@/components/Tabs';
import AuthLayout from '@/layouts/AuthLayout';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { AwsConnection } from '@/types';

type Method = AwsConnection['credential_mode'];

interface Props {
    external_id: string;
    workload_account: string | null;
    methods: Record<Method, boolean>;
    connection: AwsConnection | null;
    problem: { title: string; detail: string; code: string | null } | null;
}

const ownMethods = { assume_role: 'IAM role via CloudFormation', static: 'Access keys' };

export default function Create({ external_id, workload_account, methods, connection, problem }: Props) {
    const { base } = useWorkspace();
    const own = (['assume_role', 'static'] as const).filter((method) => methods[method]);
    const initial: Method =
        connection && methods[connection.credential_mode] ? connection.credential_mode : (own[0] ?? 'workload');

    const form = useForm({
        method: initial,
        role_arn: connection?.role_arn ?? '',
        access_key_id: connection?.access_key_id ?? '',
        secret_access_key: '',
    });
    const managed = form.data.method === 'workload';
    const [ownMethod, setOwnMethod] = useState<'assume_role' | 'static'>(
        managed ? (own[0] ?? 'static') : (initial as 'assume_role' | 'static'),
    );

    const testing = connection?.status === 'pending' && !form.processing;
    const [waiting] = useState(testing);
    usePollWhile(testing, 1500, ['connection', 'problem']);
    useEffect(() => {
        if (waiting && connection?.status === 'ready') {
            router.visit(base);
        }
    }, [waiting, connection?.status, base]);

    const choose = (method: Method) => {
        form.setData('method', method);
        form.clearErrors();
    };

    return (
        <AuthLayout
            title="Choose how Sesame sends"
            lead={
                methods.workload && own.length > 0
                    ? 'Pick one of the two. Bring your own AWS account for the lowest cost, or let Sesame handle sending for you.'
                    : 'Sesame manages SES in an AWS account you own.'
            }
            note="Self-hosted setup"
            wide
        >
            <form
                className="flex flex-col gap-3"
                onSubmit={(event) => {
                    event.preventDefault();
                    form.post(`${base}/aws-connections`);
                }}
            >
                {own.length === 0 && !methods.workload && (
                    <p className="m-0 rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">
                        No connection method is available. Give this server AWS credentials, or allow access keys with
                        ALLOW_STATIC_KEYS.
                    </p>
                )}

                {own.length > 0 && (
                    <Option
                        selected={!managed}
                        onSelect={() => choose(ownMethod)}
                        title="Use your own AWS account"
                        description="Sesame manages SES in an AWS account you own. You pay AWS directly for what you send."
                        chips={['Your AWS account required', 'Lowest cost']}
                    >
                        {own.length > 1 && (
                            <Tabs
                                options={ownMethods}
                                value={ownMethod}
                                onChange={(method) => {
                                    setOwnMethod(method);
                                    choose(method);
                                }}
                            />
                        )}
                        {ownMethod === 'assume_role' ? (
                            <div className="flex flex-col gap-2.5 rounded-[10px] bg-fill p-3.5">
                                <p className="m-0 text-[13px] text-ink-soft">
                                    1 · Launch the stack in your AWS console. It creates a role that trusts this server,
                                    with this external ID:
                                </p>
                                <div className="flex flex-wrap items-center gap-2">
                                    <div className="min-w-[240px] flex-1">
                                        <CopyField value={external_id} />
                                    </div>
                                    <a
                                        href={`/aws/cloudformation.yaml?external_id=${encodeURIComponent(external_id)}`}
                                        className={buttonClass('secondary')}
                                    >
                                        Download template
                                    </a>
                                </div>
                                <CopyField value="aws cloudformation deploy --template-file sesame-role.yaml --stack-name sesame --capabilities CAPABILITY_NAMED_IAM" />
                                <p className="m-0 text-[13px] text-ink-soft">
                                    2 · Paste the role ARN from the stack outputs:
                                </p>
                                <Field
                                    label="Role ARN"
                                    mono
                                    placeholder="arn:aws:iam::123456789012:role/SesameAccess"
                                    value={form.data.role_arn}
                                    onChange={(event) => form.setData('role_arn', event.target.value)}
                                    error={form.errors.role_arn ?? (problem ? ' ' : undefined)}
                                />
                            </div>
                        ) : (
                            <div className="flex flex-col gap-2.5 rounded-[10px] bg-fill p-3.5">
                                <div className="grid gap-2.5 sm:grid-cols-2">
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
                                <p className="m-0 text-[12.5px] text-warn">
                                    Long-lived keys work, but an assumable role is easier to rotate and audit.
                                </p>
                            </div>
                        )}
                        {problem && !managed && (
                            <div role="alert" className="flex gap-2.5 rounded-[10px] bg-bad-bg px-3.5 py-3 text-[13px]">
                                <span className="text-bad">⚠</span>
                                <div>
                                    <p className="m-0 font-semibold">{problem.title}</p>
                                    <p className="mt-0.5 mb-0 text-ink-soft">{problem.detail}</p>
                                    {problem.code && (
                                        <p className="mt-1.5 mb-0 font-mono text-xs text-ink-muted">{problem.code}</p>
                                    )}
                                </div>
                            </div>
                        )}
                    </Option>
                )}

                {own.length > 0 && methods.workload && (
                    <div className="flex items-center gap-3 text-xs text-ink-muted before:h-px before:flex-1 before:bg-line after:h-px after:flex-1 after:bg-line">
                        or
                    </div>
                )}

                {methods.workload && (
                    <Option
                        selected={managed}
                        onSelect={() => choose('workload')}
                        title="Let Sesame manage sending"
                        description="No AWS account of your own. Sesame sends with this server’s credentials, so there’s nothing else to set up."
                        chips={['Fully managed by Sesame', 'No AWS account needed']}
                    >
                        <p className="m-0 flex gap-2.5 rounded-[10px] bg-fill px-3.5 py-3 text-[13px]">
                            <span className="text-ok">✓</span>
                            <span>
                                <b>Ready to send.</b> This server’s credentials
                                {workload_account && <> (account {workload_account})</>} are already in place, so
                                there’s nothing to connect or test. You can switch to your own AWS account later in
                                Settings.
                            </span>
                        </p>
                    </Option>
                )}
                {form.errors.method && <span className="text-xs text-bad">{form.errors.method}</span>}

                <p className="m-0 text-[13px] text-ink-soft">
                    {managed
                        ? 'Next you land on your Overview, where adding a domain is the first step.'
                        : 'Sesame finds the SES regions in your account by itself. Once connected, you land on your Overview, where adding a domain is the next step.'}
                </p>

                <div className="flex items-center justify-between gap-2">
                    <ButtonLink href={base} variant="secondary">
                        Skip for now
                    </ButtonLink>
                    <Button type="submit" disabled={form.processing || testing}>
                        {managed ? 'Continue to Overview →' : testing ? 'Testing connection…' : 'Test connection'}
                    </Button>
                </div>
            </form>
        </AuthLayout>
    );
}

interface OptionProps {
    selected: boolean;
    onSelect: () => void;
    title: string;
    description: string;
    chips: string[];
    children: React.ReactNode;
}

function Option({ selected, onSelect, title, description, chips, children }: OptionProps) {
    return (
        <div
            className={`flex flex-col gap-3 rounded-[14px] border bg-surface p-3.5 ${selected ? 'border-ink shadow-[0_0_0_1px_var(--color-ink)]' : 'border-line'}`}
        >
            <button
                type="button"
                role="radio"
                aria-checked={selected}
                onClick={onSelect}
                className="flex cursor-pointer gap-3 border-0 bg-transparent p-0 text-left text-ink"
            >
                <span
                    className={`mt-0.5 grid size-[18px] shrink-0 place-items-center rounded-full border-[1.5px] ${selected ? 'border-ink' : 'border-field'}`}
                >
                    {selected && <span className="size-2 rounded-full bg-ink" />}
                </span>
                <span className="flex flex-col gap-1">
                    <b className="text-[14px]">{title}</b>
                    <span className="text-[13px] text-ink-soft">{description}</span>
                    <span className="mt-1 flex flex-wrap gap-1.5">
                        {chips.map((chip) => (
                            <span
                                key={chip}
                                className="rounded-full bg-fill px-2 py-0.5 text-[11.5px] font-semibold text-ink-muted"
                            >
                                {chip}
                            </span>
                        ))}
                    </span>
                </span>
            </button>
            {selected && <div className="flex flex-col gap-3 pl-[30px]">{children}</div>}
        </div>
    );
}
