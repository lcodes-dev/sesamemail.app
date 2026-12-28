import { router, useForm } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import RecordTable from '@/components/ui/RecordTable';
import SettingRow from '@/components/ui/SettingRow';
import { ago } from '@/lib/format';

export interface TrackingSettings {
    domain: {
        host: string;
        status: 'proving' | 'pointing' | 'on' | 'off';
        certificate_host: string | null;
        certificate_value: string | null;
        distribution_host: string | null;
        error: string | null;
        checked_at: string | null;
    } | null;
    suggested: string;
    permissions_url: string | null;
}

/** Puts tracked links on the customer's own domain, in place of Amazon's. */
export default function TrackingDomain({
    label,
    path,
    settings,
    canManage,
}: {
    label: string;
    path: string;
    settings: TrackingSettings;
    canManage: boolean;
}) {
    const form = useForm({ host: settings.suggested });
    const domain = settings.domain?.status === 'off' ? null : settings.domain;

    return (
        <SettingRow
            label={label}
            value={!domain ? 'Off' : domain.status === 'on' ? domain.host : 'Waiting for DNS'}
            problem={!!domain?.error}
            info={
                <>
                    <span>
                        Links in your emails go through Amazon’s domain to count clicks. On your own domain they look
                        like yours, and filters trust them more.
                    </span>
                    <span>
                        Sesame adds a certificate and a CloudFront distribution to your AWS account. Small volumes stay
                        within CloudFront’s free allowance.
                    </span>
                </>
            }
        >
            {!domain && !canManage && (
                <span className="text-ui text-ink-muted">Only someone who manages AWS can turn this on.</span>
            )}
            {!domain && canManage && (
                <form
                    className="flex flex-col items-start gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        form.post(path, { preserveScroll: true });
                    }}
                >
                    <Field
                        label="Name for your links"
                        value={form.data.host}
                        onChange={(e) => form.setData('host', e.target.value)}
                        error={form.errors.host}
                        hint="A name you don’t use yet, under a verified domain."
                        className="w-72 max-w-full"
                    />
                    <Button type="submit" variant="secondary" disabled={form.processing}>
                        Set up
                    </Button>
                </form>
            )}
            {domain && (
                <>
                    {domain.error && (
                        <span className="text-ui text-bad">
                            {domain.error}{' '}
                            {settings.permissions_url && (
                                <a href={settings.permissions_url} target="_blank" rel="noreferrer">
                                    Update permissions ↗
                                </a>
                            )}
                        </span>
                    )}
                    {domain.status !== 'on' && (
                        <span className="text-ui text-ink-muted">
                            {!domain.certificate_host
                                ? 'Amazon is preparing the first DNS record. This takes a few seconds.'
                                : domain.status === 'proving'
                                  ? 'Add this record where you manage your DNS. A second one follows once Amazon sees it.'
                                  : 'Now add the second record. Links switch over once it works.'}
                        </span>
                    )}
                    {domain.certificate_host && (
                        <RecordTable
                            records={[
                                {
                                    id: 'certificate',
                                    purpose: 'Proves the name is yours',
                                    record_type: 'CNAME',
                                    host: domain.certificate_host.replace(/\.$/, ''),
                                    value: domain.certificate_value?.replace(/\.$/, '') ?? '',
                                    priority: null,
                                    status: domain.status === 'proving' ? 'pending' : 'verified',
                                },
                                ...(domain.distribution_host
                                    ? [
                                          {
                                              id: 'links',
                                              purpose: 'Carries your links',
                                              record_type: 'CNAME',
                                              host: domain.host,
                                              value: domain.distribution_host,
                                              priority: null,
                                              status: domain.status === 'on' ? 'verified' : 'pending',
                                          } as const,
                                      ]
                                    : []),
                            ]}
                        />
                    )}
                    {domain.status === 'on' && (
                        <span className="text-ui text-ink-muted">
                            Keep both records. Links in emails you already sent stop working without them.
                        </span>
                    )}
                    {canManage && (
                        <span className="flex flex-wrap items-center gap-2">
                            {domain.status !== 'on' && (
                                <Button
                                    variant="secondary"
                                    onClick={() => router.put(path, {}, { preserveScroll: true })}
                                >
                                    Check now
                                </Button>
                            )}
                            <Button variant="secondary" onClick={() => router.delete(path, { preserveScroll: true })}>
                                {domain.status === 'on' ? 'Back to Amazon’s domain' : 'Cancel'}
                            </Button>
                            {domain.status !== 'on' && domain.checked_at && (
                                <span className="text-xs text-ink-muted">Checked {ago(domain.checked_at)}</span>
                            )}
                        </span>
                    )}
                </>
            )}
        </SettingRow>
    );
}
