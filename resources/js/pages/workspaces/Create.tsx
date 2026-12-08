import { Form } from '@inertiajs/react';

import Button from '@/components/Button';
import Field from '@/components/Field';
import AuthLayout from '@/layouts/AuthLayout';
import { regionName } from '@/lib/format';

export default function Create({ regions }: { regions: string[] }) {
    return (
        <AuthLayout
            title="Create your workspace"
            lead="A workspace is your team's place in Sesame. You'll connect its AWS account next."
        >
            <Form action="/workspaces" method="post" className="flex flex-col gap-3">
                {({ errors, processing }) => (
                    <>
                        <Field
                            label="Workspace name"
                            name="name"
                            placeholder="Acme"
                            required
                            autoFocus
                            error={errors.name}
                        />
                        <label className="flex flex-col gap-1.5">
                            <span className="text-[12.5px] font-semibold text-ink-muted">Home region</span>
                            <select
                                name="home_region"
                                defaultValue={regions[0]}
                                className={`h-10 cursor-pointer rounded-lg border bg-surface px-2.5 text-base outline-none focus:border-primary sm:text-sm ${errors.home_region ? 'border-bad' : 'border-line'}`}
                            >
                                {regions.map((region) => (
                                    <option key={region} value={region}>
                                        {regionName(region)} · {region}
                                    </option>
                                ))}
                            </select>
                            {errors.home_region ? (
                                <span className="text-xs text-bad">{errors.home_region}</span>
                            ) : (
                                <span className="text-xs text-ink-muted">
                                    Sesame keeps this workspace's data here and sets up sending here first.
                                </span>
                            )}
                        </label>
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Create workspace
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
