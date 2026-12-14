import { Form } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Field, { SelectField } from '@/components/ui/Field';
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
                        <SelectField
                            label="Home region"
                            name="home_region"
                            defaultValue={regions[0]}
                            error={errors.home_region}
                            hint="Sesame keeps this workspace's data here and sets up sending here first."
                        >
                            {regions.map((region) => (
                                <option key={region} value={region}>
                                    {regionName(region)} · {region}
                                </option>
                            ))}
                        </SelectField>
                        <Button type="submit" disabled={processing} className="mt-1 w-full">
                            Create workspace
                        </Button>
                    </>
                )}
            </Form>
        </AuthLayout>
    );
}
