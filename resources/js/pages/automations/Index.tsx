import { Link } from '@inertiajs/react';

import { triggerSummary } from '@/components/automations/flow';
import Recipes from '@/components/automations/Recipes';
import { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { AutomationRecipe, AutomationStatus, AutomationTrigger } from '@/types';

interface Row {
    id: string;
    name: string;
    status: AutomationStatus;
    problem: string | null;
    trigger: AutomationTrigger;
    list: string | null;
    running: number;
    finished: number;
    sent: number;
}

export const statuses: Record<AutomationStatus, string> = { draft: 'Off', active: 'On', paused: 'Off' };

export default function Index({ automations, recipes }: { automations: Row[]; recipes: AutomationRecipe[] }) {
    const { base } = useWorkspace();
    if (automations.length === 0) {
        return (
            <AppLayout title="Automations">
                <PageHeader title="Automations" description="Emails that go out by themselves." />
                <Recipes recipes={recipes} />
            </AppLayout>
        );
    }

    return (
        <AppLayout title="Automations">
            <PageHeader
                title="Automations"
                description="Emails that go out by themselves."
                actions={<ButtonLink href={`${base}/automations/create`}>New automation</ButtonLink>}
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Automation</th>
                            <th>Status</th>
                            <th>In it now</th>
                            <th className="max-sm:hidden">Finished</th>
                            <th className="max-sm:hidden">Emails sent</th>
                        </tr>
                    </thead>
                    <tbody>
                        {automations.map((automation) => (
                            <tr key={automation.id}>
                                <td>
                                    <Link
                                        href={`${base}/automations/${automation.id}`}
                                        className="font-semibold text-ink"
                                    >
                                        {automation.name}
                                    </Link>
                                    <span className="block text-xs text-ink-muted">
                                        {triggerSummary(
                                            automation.trigger,
                                            automation.list ? { name: automation.list } : null,
                                        )}
                                    </span>
                                </td>
                                <td>
                                    {automation.problem && automation.status === 'active' ? (
                                        <Pill tone="bad">Waiting</Pill>
                                    ) : (
                                        <Pill tone={automation.status === 'active' ? 'ok' : 'neutral'}>
                                            {statuses[automation.status]}
                                        </Pill>
                                    )}
                                </td>
                                <td className="tabular-nums">{number(automation.running)}</td>
                                <td className="tabular-nums max-sm:hidden">{number(automation.finished)}</td>
                                <td className="tabular-nums max-sm:hidden">{number(automation.sent)}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </Card>
        </AppLayout>
    );
}
