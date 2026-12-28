import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { triggerSummary } from '@/components/automations/flow';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { FormDrawer } from '@/components/ui/Drawer';
import PageHeader from '@/components/ui/PageHeader';
import Pill from '@/components/ui/Pill';
import RadioCards from '@/components/ui/RadioCards';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { AutomationStatus, AutomationTrigger } from '@/types';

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

interface Recipe {
    key: string;
    name: string;
    description: string;
}

export const statuses: Record<AutomationStatus, string> = { draft: 'Draft', active: 'On', paused: 'Paused' };

export default function Index({ automations, recipes }: { automations: Row[]; recipes: Recipe[] }) {
    const { base } = useWorkspace();
    const [creating, setCreating] = useState(false);

    return (
        <AppLayout title="Automations">
            <PageHeader
                title="Automations"
                description="Emails that go out one person at a time, once something happens."
                actions={<Button onClick={() => setCreating(true)}>New automation</Button>}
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
                                        <Pill status={automation.status}>{statuses[automation.status]}</Pill>
                                    )}
                                </td>
                                <td className="tabular-nums">{number(automation.running)}</td>
                                <td className="tabular-nums max-sm:hidden">{number(automation.finished)}</td>
                                <td className="tabular-nums max-sm:hidden">{number(automation.sent)}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {automations.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No automations yet.</p>}
            </Card>

            {creating && (
                <NewAutomation recipes={recipes} path={`${base}/automations`} onClose={() => setCreating(false)} />
            )}
        </AppLayout>
    );
}

function NewAutomation({ recipes, path, onClose }: { recipes: Recipe[]; path: string; onClose: () => void }) {
    const [recipe, setRecipe] = useState(recipes[0].key);

    return (
        <FormDrawer
            title="New automation"
            description="Pick where to start. You can change everything, and nothing is sent until you turn it on."
            submitLabel="Continue"
            onClose={onClose}
            onSubmit={() => router.post(path, { recipe, time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone })}
        >
            <RadioCards
                name="recipe"
                value={recipe}
                onChange={setRecipe}
                options={recipes.map(({ key, name, description }) => ({ value: key, title: name, description }))}
            />
        </FormDrawer>
    );
}
