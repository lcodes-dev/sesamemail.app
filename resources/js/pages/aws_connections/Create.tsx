import { useForm, usePage } from '@inertiajs/react';

import Button, { ButtonLink, buttonClass } from '@/components/Button';
import CopyField from '@/components/CopyField';
import Field from '@/components/Field';
import Stepper from '@/components/Stepper';
import AuthLayout from '@/layouts/AuthLayout';

type Method = 'assume_role' | 'static' | 'workload';

interface Props {
    external_id: string;
    workload_account: string | null;
    methods: Record<Method, boolean>;
    regions: string[];
    selected: string[];
    connection: {
        credential_mode: Method;
        role_arn: string | null;
        access_key_id: string | null;
    } | null;
}

const cards: { method: Method; title: string; description: string }[] = [
    {
        method: 'assume_role',
        title: 'IAM role via CloudFormation',
        description: 'Recommended. Scoped permissions, external ID, revocable any time.',
    },
    { method: 'static', title: 'Access keys', description: 'Paste an IAM user’s access key pair.' },
    {
        method: 'workload',
        title: 'Use this server’s credentials',
        description: 'Sesame already runs with AWS credentials. Manage SES in that account.',
    },
];

export default function Create({ external_id, workload_account, methods, regions, selected, connection }: Props) {
    const { workspace } = usePage().props;
    const available = cards.filter((card) => methods[card.method]);
    const initial =
        connection && methods[connection.credential_mode]
            ? connection.credential_mode
            : (available[0]?.method ?? 'assume_role');

    const form = useForm({
        method: initial,
        role_arn: connection?.role_arn ?? '',
        access_key_id: connection?.access_key_id ?? '',
        secret_access_key: '',
        regions: selected.filter((region) => regions.includes(region)),
    });

    if (!workspace) {
        return null;
    }

    const base = `/w/${workspace.slug}`;
    const templateUrl = `/aws/cloudformation.yaml?external_id=${encodeURIComponent(external_id)}`;
    const toggleRegion = (region: string) =>
        form.setData(
            'regions',
            form.data.regions.includes(region)
                ? form.data.regions.filter((other) => other !== region)
                : [...form.data.regions, region],
        );

    return (
        <AuthLayout
            title="Connect your AWS account"
            lead="Sesame needs a role in your account to manage identities, configuration sets and event destinations in SES."
            note="Self-hosted setup"
            wide
        >
            <Stepper steps={['Connect AWS', 'Verify access', 'Add a domain', 'Ready']} current={0} />

            <form
                className="flex flex-col gap-4"
                onSubmit={(event) => {
                    event.preventDefault();
                    form.post(`${base}/aws-connections`);
                }}
            >
                {available.length === 0 ? (
                    <p className="rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">
                        No connection method is available. Give this server AWS credentials, or allow access keys with
                        ALLOW_STATIC_KEYS.
                    </p>
                ) : (
                    <div className="grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-2">
                        {available.map((card) => (
                            <button
                                key={card.method}
                                type="button"
                                onClick={() => form.setData('method', card.method)}
                                className={`cursor-pointer rounded-[9px] border bg-surface p-3.5 text-left ${
                                    form.data.method === card.method
                                        ? 'border-ink shadow-[0_0_0_1px_var(--color-ink)]'
                                        : 'border-line'
                                }`}
                            >
                                <div className="font-semibold">{card.title}</div>
                                <div className="mt-0.5 text-[12.5px] text-ink-muted">{card.description}</div>
                            </button>
                        ))}
                    </div>
                )}
                {form.errors.method && <span className="text-xs text-bad">{form.errors.method}</span>}

                {!methods.assume_role && (
                    <p className="text-[12.5px] text-ink-muted">
                        A role needs this server to run with AWS credentials of its own, so it can assume it.
                    </p>
                )}

                {form.data.method === 'assume_role' && (
                    <div className="flex flex-col gap-2.5 rounded-[9px] bg-page p-3.5">
                        <p className="text-[13px] text-ink-soft">
                            1 · Launch the stack in your AWS console. It creates a role that trusts this server, with
                            this external ID:
                        </p>
                        <div className="flex flex-wrap items-center gap-2">
                            <div className="min-w-[240px] flex-1">
                                <CopyField value={external_id} />
                            </div>
                            <a href={templateUrl} className={buttonClass('secondary')}>
                                Download template
                            </a>
                        </div>
                        <CopyField
                            value={`aws cloudformation deploy --template-file sesame-role.yaml --stack-name sesame --capabilities CAPABILITY_NAMED_IAM`}
                        />
                        <p className="text-[13px] text-ink-soft">2 · Paste the role ARN from the stack outputs:</p>
                        <Field
                            label="Role ARN"
                            mono
                            placeholder="arn:aws:iam::123456789012:role/SesameAccess"
                            value={form.data.role_arn}
                            onChange={(event) => form.setData('role_arn', event.target.value)}
                            error={form.errors.role_arn}
                        />
                    </div>
                )}

                {form.data.method === 'static' && (
                    <>
                        <div className="grid grid-cols-2 gap-2.5">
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
                        <p className="text-[12.5px] text-warn">
                            Long-lived keys work, but an assumable role is easier to rotate and audit.
                        </p>
                    </>
                )}

                {form.data.method === 'workload' && workload_account && (
                    <p className="rounded-[9px] bg-page p-3.5 text-[13px] text-ink-soft">
                        Sesame will manage SES in account <span className="font-mono">{workload_account}</span> with the
                        credentials it already runs with.
                    </p>
                )}

                <div className="flex flex-col gap-1.5">
                    <span className="text-[12.5px] font-medium">Regions to manage</span>
                    <div className="flex flex-wrap gap-1.5">
                        {regions.map((region) => {
                            const on = form.data.regions.includes(region);

                            return (
                                <button
                                    key={region}
                                    type="button"
                                    aria-pressed={on}
                                    onClick={() => toggleRegion(region)}
                                    className={`h-[30px] cursor-pointer rounded-full border px-[11px] font-mono text-xs ${
                                        on ? 'border-ink bg-ink text-white' : 'border-field bg-surface text-ink-soft'
                                    }`}
                                >
                                    {region}
                                </button>
                            );
                        })}
                    </div>
                    {form.errors.regions && <span className="text-xs text-bad">{form.errors.regions}</span>}
                </div>

                <div className="mt-1 flex items-center justify-between gap-2">
                    <ButtonLink href={base} variant="secondary">
                        Skip for now
                    </ButtonLink>
                    <Button
                        type="submit"
                        disabled={form.processing || available.length === 0 || form.data.regions.length === 0}
                    >
                        Test connection
                    </Button>
                </div>
            </form>
        </AuthLayout>
    );
}
