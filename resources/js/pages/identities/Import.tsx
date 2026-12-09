import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

interface Props {
    regions: { region: string; identities: { name: string; verified: boolean }[]; error: string | null }[];
    update_permissions_url: string | null;
}

export default function Import({ regions, update_permissions_url }: Props) {
    const { base } = useWorkspace();
    const [importing, setImporting] = useState<string | null>(null);
    const importIdentity = (name: string, region: string) => {
        setImporting(`${region}/${name}`);
        router.post(`${base}/identities`, { name, region }, { onFinish: () => setImporting(null) });
    };

    return (
        <AppLayout title="Import from AWS" parent={{ label: 'Senders', href: `${base}/identities` }}>
            <PageHeader
                title="Import from AWS"
                description="Domains and addresses already in SES. Importing one lets Sesame send from it and follow its status. Sesame never changes or deletes it in AWS."
            />

            {update_permissions_url && (
                <div className="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-warn-bg px-3.5 py-3 text-[13px] text-warn">
                    <span className="flex-1">
                        Sesame’s role needs a new permission to list your identities. Update the stack in the AWS
                        console, then reload this page.
                    </span>
                    <a href={update_permissions_url} target="_blank" rel="noopener" className="font-semibold text-warn">
                        Update permissions ↗
                    </a>
                </div>
            )}

            <div className="flex flex-col gap-3">
                {regions.length === 0 && <p className="m-0 text-ink-muted">No region has finished setting up yet.</p>}
                {regions.map(({ region, identities, error }) => (
                    <Card
                        key={region}
                        title={regionName(region)}
                        description={<span className="font-mono">{region}</span>}
                        flush
                    >
                        {error ? (
                            <p className="m-0 px-3.5 py-4 text-bad">{error}</p>
                        ) : identities.length === 0 ? (
                            <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing left to import here.</p>
                        ) : (
                            <table className="w-full border-collapse text-[13px]">
                                <tbody>
                                    {identities.map((identity) => (
                                        <tr key={identity.name} className="border-t border-divider first:border-t-0">
                                            <td className="px-3.5 py-2.5 font-semibold">{identity.name}</td>
                                            <td className="px-3.5 py-2.5 text-ink-muted">
                                                {identity.name.includes('@') ? 'Address' : 'Domain'}
                                            </td>
                                            <td className="px-3.5 py-2.5">
                                                <Pill status={identity.verified ? 'verified' : 'pending'}>
                                                    {identity.verified ? 'Verified' : 'Not verified'}
                                                </Pill>
                                            </td>
                                            <td className="px-3.5 py-2.5 text-right">
                                                <Button
                                                    variant="secondary"
                                                    disabled={importing !== null}
                                                    onClick={() => importIdentity(identity.name, region)}
                                                >
                                                    {importing === `${region}/${identity.name}`
                                                        ? 'Importing…'
                                                        : 'Import'}
                                                </Button>
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        )}
                    </Card>
                ))}
            </div>
        </AppLayout>
    );
}
