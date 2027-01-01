import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import { FormDrawer } from '@/components/ui/Drawer';
import Field from '@/components/ui/Field';
import Menu from '@/components/ui/Menu';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import RadioCards from '@/components/ui/RadioCards';
import Tabs from '@/components/ui/Tabs';
import AppLayout from '@/layouts/AppLayout';
import { number, when } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

interface SenderRule {
    id: string;
    pattern: string;
    kind: 'block' | 'allow';
    reason: string | null;
    hits: number;
    last_hit_at: string | null;
    created_at: string;
}

type Filter = 'all' | 'block' | 'allow';

export default function Index({ sender_rules }: { sender_rules: SenderRule[] }) {
    const { base } = useWorkspace();
    const [filter, setFilter] = useState<Filter>('all');
    const [adding, setAdding] = useState(false);
    const visible = filter === 'all' ? sender_rules : sender_rules.filter((rule) => rule.kind === filter);

    return (
        <AppLayout title="Sender rules" parent={{ label: 'Inbox', href: `${base}/inboxes` }}>
            <PageHeader
                title="Sender rules"
                description="Addresses and domains Sesame blocks from your inbox, or always lets through."
                actions={<Button onClick={() => setAdding(true)}>Add rule</Button>}
            />

            <div className="flex flex-col gap-3">
                <Tabs
                    value={filter}
                    onChange={setFilter}
                    options={{ all: 'All', block: 'Blocked', allow: 'Allowed' }}
                />
                <div className="max-w-[760px] overflow-hidden rounded-card border border-line bg-surface shadow-card">
                    {visible.length === 0 ? (
                        <p className="m-0 px-4 py-8 text-center text-sm text-ink-muted">
                            {filter === 'all'
                                ? 'No sender rules yet. Block a sender from a conversation, or add a rule here.'
                                : `No ${filter === 'block' ? 'blocked' : 'allowed'} senders yet.`}
                        </p>
                    ) : (
                        visible.map((rule) => (
                            <div
                                key={rule.id}
                                className="flex items-start gap-3 border-t border-line px-4 py-3 first:border-t-0"
                            >
                                <div className="min-w-0 flex-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <span className="font-mono text-ui font-semibold text-ink">{rule.pattern}</span>
                                        <Pill tone={rule.kind === 'block' ? 'bad' : 'ok'}>
                                            {rule.kind === 'block' ? 'Blocked' : 'Allowed'}
                                        </Pill>
                                    </div>
                                    {rule.reason && (
                                        <span className="mt-0.5 block truncate text-ui text-ink-muted">
                                            {rule.reason}
                                        </span>
                                    )}
                                    <span className="mt-0.5 block text-xs text-ink-muted">
                                        {number(rule.hits)} {rule.hits === 1 ? 'hit' : 'hits'}
                                        {rule.last_hit_at && ` · last hit ${when(rule.last_hit_at)}`}
                                    </span>
                                </div>
                                <Menu
                                    label={`Actions for ${rule.pattern}`}
                                    items={[
                                        {
                                            label: 'Delete',
                                            danger: true,
                                            onSelect: () =>
                                                router.delete(`${base}/sender-rules/${rule.id}`, {
                                                    preserveScroll: true,
                                                }),
                                        },
                                    ]}
                                />
                            </div>
                        ))
                    )}
                </div>
            </div>

            {adding && <Editor path={`${base}/sender-rules`} onClose={() => setAdding(false)} />}
        </AppLayout>
    );
}

function Editor({ path, onClose }: { path: string; onClose: () => void }) {
    const form = useForm<{ pattern: string; kind: 'block' | 'allow'; reason: string }>({
        pattern: '',
        kind: 'block',
        reason: '',
    });
    const submit = () => {
        form.post(path, { preserveScroll: true, onSuccess: onClose });
    };

    return (
        <FormDrawer
            title="Add sender rule"
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Add rule"
            submitting={form.processing}
            disabled={form.data.pattern.trim() === ''}
        >
            <RadioCards<'block' | 'allow'>
                name="rule-kind"
                value={form.data.kind}
                onChange={(kind) => form.setData('kind', kind)}
                options={[
                    {
                        value: 'block',
                        title: 'Block',
                        description: 'Stop future mail from this sender from reaching your inboxes.',
                    },
                    {
                        value: 'allow',
                        title: 'Allow',
                        description: 'Always file mail from this sender in the inbox, even when SES flags it as spam.',
                    },
                ]}
            />
            <Field
                label="Email or domain"
                autoFocus
                mono
                autoCapitalize="none"
                spellCheck={false}
                placeholder="alice@example.com or @example.com"
                hint="Use an email address for one sender, or @domain.com for everyone at a domain."
                value={form.data.pattern}
                onChange={(event) => form.setData('pattern', event.target.value)}
                error={form.errors.pattern}
            />
            <Field
                label="Reason"
                placeholder="Optional — why are you adding this rule?"
                maxLength={255}
                value={form.data.reason}
                onChange={(event) => form.setData('reason', event.target.value)}
                error={form.errors.reason}
            />
        </FormDrawer>
    );
}
