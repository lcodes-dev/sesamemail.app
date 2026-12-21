import { Link, useForm } from '@inertiajs/react';

import AutoReply from '@/components/inboxes/AutoReply';
import DeliveryChoice from '@/components/inboxes/DeliveryChoice';
import Drawer, { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import InboxKindChoice from '@/components/inboxes/InboxKindChoice';
import { UpdatePermissionsNotice } from '@/components/ui/Notice';
import { useWorkspace } from '@/lib/hooks';
import type { InboxKind } from '@/types';

export function InboxPrerequisites({ updateUrl }: { updateUrl: string | null }) {
    const { base } = useWorkspace();

    if (updateUrl) {
        return (
            <UpdatePermissionsNotice
                url={updateUrl}
                title="First, let Sesame receive email in your AWS account."
                actionLabel="Update the Sesame stack ↗"
                stacked
            >
                Update the Sesame stack in the AWS console, then come back here. It takes about a minute.
            </UpdatePermissionsNotice>
        );
    }

    return (
        <p className="m-0 text-ui">
            An inbox needs a verified domain.{' '}
            <Link href={`${base}/identities?add=domain`} className="font-semibold text-ink">
                Add a domain
            </Link>{' '}
            first.
        </p>
    );
}

export interface DomainChoice {
    id: string;
    name: string;
    imported: boolean;
}

export default function CreateInboxDrawer({
    domains,
    updateUrl,
    onClose,
}: {
    domains: DomainChoice[];
    updateUrl: string | null;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useForm({
        name: '',
        local_part: '',
        identity_id: domains[0]?.id ?? '',
        kind: 'shared' as InboxKind,
        forwarded: true,
        direct: false,
        auto_reply: false,
        auto_reply_text: 'Thanks, we got your message (#{{conversation.number}}). We’ll reply soon.',
    });
    const domain = domains.find((choice) => choice.id === form.data.identity_id);
    const local = form.data.local_part.trim().toLowerCase() || 'support';
    const valid = form.data.name.trim() !== '' && form.data.local_part.trim() !== '' && domain !== undefined;
    const submit = () => valid && form.post(`${base}/inboxes`);
    const input =
        'h-10 rounded-lg border border-line bg-surface px-3 text-base outline-none focus:border-primary aria-invalid:border-bad sm:text-sm';

    if (updateUrl || domains.length === 0) {
        return (
            <Drawer title="Create inbox" onClose={onClose}>
                <InboxPrerequisites updateUrl={updateUrl} />
            </Drawer>
        );
    }

    return (
        <FormDrawer
            title="Create inbox"
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Create and set up"
            submitting={form.processing}
            disabled={!valid}
            cancelLabel={null}
            note={
                form.data.forwarded
                    ? 'Next: forward your email, about two minutes'
                    : form.data.direct
                      ? 'Next: add one DNS record'
                      : 'Next: send a test'
            }
        >
            <Field
                label="Name"
                autoFocus
                value={form.data.name}
                placeholder="Support"
                onChange={(event) => {
                    const name = event.target.value;
                    const suggested = form.data.name.toLowerCase().replace(/[^a-z0-9.]/g, '');
                    form.setData((data) => ({
                        ...data,
                        name,
                        local_part:
                            data.local_part === '' || data.local_part === suggested
                                ? name.toLowerCase().replace(/[^a-z0-9.]/g, '')
                                : data.local_part,
                    }));
                }}
                error={form.errors.name}
            />

            <div className="flex flex-col gap-1.5">
                <span className="text-ui font-semibold text-ink-muted">Email address people write to</span>
                <div className="flex items-center gap-2">
                    <input
                        aria-label="Address"
                        autoCapitalize="none"
                        spellCheck={false}
                        value={form.data.local_part}
                        placeholder="support"
                        onChange={(event) => form.setData('local_part', event.target.value)}
                        aria-invalid={form.errors.local_part !== undefined}
                        className={`${input} min-w-0 flex-1`}
                    />
                    <span className="text-ink-muted">@</span>
                    <select
                        aria-label="Domain"
                        value={form.data.identity_id}
                        onChange={(event) => {
                            const identityId = event.target.value;
                            const imported = domains.find((choice) => choice.id === identityId)?.imported ?? false;
                            form.setData((data) => ({
                                ...data,
                                identity_id: identityId,
                                direct: data.direct && !imported,
                                forwarded: data.forwarded || (data.direct && imported),
                            }));
                        }}
                        className={`${input} cursor-pointer`}
                    >
                        {domains.map((choice) => (
                            <option key={choice.id} value={choice.id}>
                                {choice.name}
                            </option>
                        ))}
                    </select>
                </div>
                {(form.errors.local_part || form.errors.identity_id) && (
                    <span className="text-xs text-bad">{form.errors.local_part ?? form.errors.identity_id}</span>
                )}
            </div>

            <DeliveryChoice
                local={local}
                domain={domain?.name ?? ''}
                imported={domain?.imported ?? false}
                value={form.data.direct ? 'direct' : form.data.forwarded ? 'forward' : 'subdomain'}
                onChange={(delivery) =>
                    form.setData((data) => ({
                        ...data,
                        forwarded: delivery === 'forward',
                        direct: delivery === 'direct',
                    }))
                }
            />

            <InboxKindChoice value={form.data.kind} onChange={(kind) => form.setData('kind', kind)} />

            {form.data.kind === 'support' && (
                <AutoReply
                    enabled={form.data.auto_reply}
                    text={form.data.auto_reply_text}
                    onToggle={(enabled) => form.setData('auto_reply', enabled)}
                    onText={(text) => form.setData('auto_reply_text', text)}
                />
            )}
        </FormDrawer>
    );
}
