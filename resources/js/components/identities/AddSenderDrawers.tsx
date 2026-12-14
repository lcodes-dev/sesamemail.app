import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import Notice from '@/components/ui/Notice';
import { regionName } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Identity } from '@/types';

export type SenderRegion = { region: string; production: boolean };

export const domainPattern = /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?$/;
const addressPattern = /^([a-z0-9.!#$%&'*+/=?^_`{|}~-]+)@(.+)$/;
const freeInboxes = /^(gmail|googlemail|yahoo|outlook|hotmail|live|icloud|me|aol|proton|protonmail|gmx)\./;

function useSenderForm(regions: SenderRegion[], initial: string) {
    const { home_region } = useWorkspace();

    return useForm({
        name: initial,
        region: regions.some(({ region }) => region === home_region) ? home_region : regions[0].region,
    });
}

export function RegionPicker({
    regions,
    value,
    error,
    onChange,
}: {
    regions: SenderRegion[];
    value: string;
    error?: string;
    onChange: (region: string) => void;
}) {
    const [choosing, setChoosing] = useState(false);
    const region = regions.find((choice) => choice.region === value) ?? regions[0];

    return (
        <div className="rounded-control border border-line bg-surface px-3.5 py-2.5 text-ui">
            <div className="flex items-center gap-2">
                <span>
                    Sends from <code className="font-mono">{region.region}</code>
                    <span className="text-ink-muted">
                        {' '}
                        · {regionName(region.region)}, {region.production ? 'production' : 'sandbox'}
                    </span>
                </span>
                {regions.length > 1 && (
                    <button
                        type="button"
                        onClick={() => setChoosing(!choosing)}
                        className="ml-auto cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink"
                    >
                        {choosing ? 'Done' : 'Change'}
                    </button>
                )}
            </div>
            {choosing && (
                <div className="mt-2.5 flex flex-wrap gap-1.5">
                    {regions.map((choice) => (
                        <button
                            key={choice.region}
                            type="button"
                            aria-pressed={value === choice.region}
                            onClick={() => onChange(choice.region)}
                            className="min-h-9 cursor-pointer rounded-full border border-line bg-surface px-3 font-mono text-ui font-semibold text-ink aria-pressed:border-ink aria-pressed:bg-ink aria-pressed:text-page"
                        >
                            {choice.region}
                        </button>
                    ))}
                </div>
            )}
            {error && <span className="text-xs text-bad">{error}</span>}
        </div>
    );
}

export function AddDomain({
    regions,
    initial,
    onClose,
}: {
    regions: SenderRegion[];
    initial: string;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useSenderForm(regions, initial);
    const value = form.data.name.trim().toLowerCase();
    const valid = domainPattern.test(value);
    const error =
        form.errors.name ??
        (value !== '' && !valid
            ? value.includes('@')
                ? 'That’s an address. Add it under Every address instead.'
                : 'That’s not a domain. Add its ending, like acme.io.'
            : undefined);

    return (
        <FormDrawer
            title="Add a domain"
            onClose={onClose}
            onSubmit={() => valid && form.post(`${base}/identities`)}
            submitLabel="Add domain"
            submitting={form.processing}
            disabled={!valid}
            cancelLabel={null}
            note={valid ? `Opens ${value} with its DNS records` : 'Enter a domain to continue'}
        >
            <p className="m-0 text-ink-muted">
                Any address at the domain can send, signed with your DKIM. You’ll add a few DNS records on its page.
            </p>
            <Field
                label="Domain"
                autoFocus
                autoCapitalize="none"
                spellCheck={false}
                placeholder="acme.io"
                value={form.data.name}
                onChange={(event) => form.setData('name', event.target.value)}
                error={error}
                className="h-11 px-3"
            />
            <RegionPicker
                regions={regions}
                value={form.data.region}
                error={form.errors.region}
                onChange={(region) => form.setData('region', region)}
            />
        </FormDrawer>
    );
}

export function AddAddress({
    regions,
    domains,
    initial,
    onClose,
}: {
    regions: SenderRegion[];
    domains: Identity[];
    initial: string;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useSenderForm(regions, initial);
    const [sending, setSending] = useState(false);
    const value = form.data.name.trim().toLowerCase();
    const match = value.match(addressPattern);
    const host = match?.[2] ?? '';
    const valid = match !== null && domainPattern.test(host);
    const domain = valid ? domains.find((candidate) => candidate.name === host) : undefined;
    const freeInbox = valid && !domain && freeInboxes.test(host) ? host : null;
    const suggestion = domains[0] && match && `${match[1]}@${domains[0].name}`;
    const error =
        form.errors.name ?? (value !== '' && !valid ? 'That’s not an email address, like billing@acme.io.' : undefined);

    const submit = () => {
        if (!valid) {
            return;
        }
        if (domain && match) {
            router.post(
                `${base}/identities/${domain.id}/senders`,
                { local_part: match[1] },
                {
                    onStart: () => setSending(true),
                    onFinish: () => setSending(false),
                    onSuccess: onClose,
                    onError: (errors) => form.setError('name', errors.local_part ?? ''),
                },
            );
            return;
        }
        form.post(`${base}/identities`);
    };

    return (
        <FormDrawer
            title="Add an address"
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Add address"
            submitting={form.processing || sending}
            disabled={!valid}
            cancelLabel={null}
            note={
                !valid
                    ? 'Enter an email address to continue'
                    : domain
                      ? `Ready to send: ${domain.name} is verified`
                      : `Emails ${value} a link to confirm`
            }
        >
            <p className="m-0 text-ink-muted">
                An address at one of your domains is ready at once. Any other address is confirmed with one click in an
                email, with no DNS.
            </p>
            <Field
                label="Email address"
                autoFocus
                onFocus={(event) => initial.startsWith('@') && event.currentTarget.setSelectionRange(0, 0)}
                inputMode="email"
                autoCapitalize="none"
                spellCheck={false}
                placeholder={domains[0] ? `hello@${domains[0].name}` : 'hello@acme.io'}
                value={form.data.name}
                onChange={(event) => form.setData('name', event.target.value)}
                error={error}
                className="h-11 px-3"
            />

            {freeInbox && (
                <Notice tone="warn">
                    <b className="block">
                        {freeInbox.charAt(0).toUpperCase() + freeInbox.split('.')[0].slice(1)} addresses usually land in
                        spam
                    </b>
                    <p className="mt-1 mb-2 text-ink-muted">
                        {freeInbox} doesn’t let other servers send as @{freeInbox}, so mail sent from it through SES
                        fails DMARC at most providers. Use an address on your own domain
                        {suggestion && `, like ${suggestion}`}.
                    </p>
                    {suggestion && (
                        <button
                            type="button"
                            className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                            onClick={() => form.setData('name', suggestion)}
                        >
                            Use {suggestion}
                        </button>
                    )}
                </Notice>
            )}

            {!domain && (
                <RegionPicker
                    regions={regions}
                    value={form.data.region}
                    error={form.errors.region}
                    onChange={(region) => form.setData('region', region)}
                />
            )}
        </FormDrawer>
    );
}
