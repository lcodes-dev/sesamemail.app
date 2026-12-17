import { Form, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import Notice from '@/components/ui/Notice';
import Select from '@/components/ui/Select';
import AuthLayout from '@/layouts/AuthLayout';
import { regionGroup, regionName } from '@/lib/format';

interface Props {
    locked: boolean;
    code?: string;
    regions?: string[];
    region?: string;
    aws_account?: string;
}

export default function Setup({ locked, code = '', regions = [], region: defaultRegion = '', aws_account }: Props) {
    const { saas_enabled } = usePage().props;
    const [region, setRegion] = useState(defaultRegion);

    if (locked) {
        return (
            <AuthLayout
                title="Set up Sesame"
                lead="Open the setup link from your server to create the owner account."
                note="First run"
            >
                <div className="flex flex-col gap-2 text-ui text-ink-soft">
                    <p className="m-0">Sesame prints it when it starts. To see it again, run one of these:</p>
                    <ul className="m-0 flex list-none flex-col gap-1.5 p-0 font-mono text-xs">
                        <li>docker compose exec sesame /app/sesame setup:link</li>
                        <li>sudo -u sesame /opt/sesame/sesame setup:link</li>
                    </ul>
                </div>
            </AuthLayout>
        );
    }

    return (
        <AuthLayout
            title="Set up Sesame"
            lead={
                saas_enabled
                    ? 'Create the platform owner account. Workspaces are created by customers when they sign up.'
                    : 'Create your account and the workspace your team sends from. You can invite others later.'
            }
            note="First run"
        >
            <Form action="/setup" method="post" className="flex flex-col gap-3">
                {({ errors, processing }) => (
                    <>
                        <input type="hidden" name="code" value={code} />
                        {errors.code && (
                            <Notice tone="bad" className="text-ui text-ink">
                                {errors.code}
                            </Notice>
                        )}
                        <Field
                            label="Your name"
                            name="name"
                            autoComplete="name"
                            required
                            autoFocus
                            error={errors.name}
                        />
                        <Field
                            label="Email"
                            name="email"
                            type="email"
                            autoComplete="email"
                            required
                            error={errors.email}
                        />
                        <Field
                            label="Password"
                            name="password"
                            type="password"
                            autoComplete="new-password"
                            required
                            error={errors.password}
                        />
                        <Field
                            label="Confirm password"
                            name="password_confirmation"
                            type="password"
                            autoComplete="new-password"
                            required
                        />
                        {!saas_enabled && (
                            <>
                                <Field
                                    label="Workspace name"
                                    name="workspace"
                                    placeholder="Acme"
                                    hint="Usually your company or product. Defaults to your name."
                                    error={errors.workspace}
                                />
                                <input type="hidden" name="region" value={region} />
                                <Select
                                    label="AWS region you send from"
                                    searchable
                                    searchPlaceholder="Search AWS regions…"
                                    value={region}
                                    onChange={setRegion}
                                    error={errors.region}
                                    hint="Pick the one closest to your recipients. You can add regions later."
                                    options={regions.map((name) => ({
                                        value: name,
                                        label: regionName(name),
                                        detail: name,
                                        group: regionGroup(name),
                                    }))}
                                />
                                {aws_account && (
                                    <p className="m-0 text-xs text-ink-muted">
                                        This server has AWS credentials for account{' '}
                                        <span className="font-mono">{aws_account}</span>. Sesame connects to it as soon
                                        as you create your account.
                                    </p>
                                )}
                            </>
                        )}
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Create account
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
