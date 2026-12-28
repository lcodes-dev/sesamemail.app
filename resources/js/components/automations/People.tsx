import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { all, nameOf } from '@/components/automations/flow';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Drawer from '@/components/ui/Drawer';
import LoadMore from '@/components/ui/LoadMore';
import Pill from '@/components/ui/Pill';
import { dateTime } from '@/lib/format';
import { label } from '@/lib/labels';
import type { AutomationStep, Enrollment } from '@/types';

const outcomes: Record<Enrollment['steps'][number]['outcome'], string> = {
    sent: 'Sent',
    waited: 'Waited',
    yes: 'Yes',
    no: 'No',
    done: 'Done',
    not_sent: 'Not sent',
};

/** Who is and was in the automation. One person's way through it opens in a drawer. */
export default function People({
    people,
    steps,
    path,
    contacts,
}: {
    people: { data: Enrollment[] };
    steps: AutomationStep[];
    path: string;
    contacts: string;
}) {
    const [shown, setShown] = useState<string | null>(null);
    const person = people.data.find(({ id }) => id === shown);
    const names = new Map(all(steps).map((step) => [step.id, nameOf(step)]));
    const where = (enrollment: Enrollment) => {
        if (enrollment.status !== 'running') {
            return enrollment.reason ? label(enrollment.reason) : '';
        }
        const next = names.get(enrollment.step_id ?? '') ?? 'An earlier version';

        if (enrollment.waiting_for === 'a reader') {
            return 'Has time to read the last email';
        }

        return enrollment.waiting_for ? `Waits for ${enrollment.waiting_for}` : `Next: ${next}`;
    };

    return (
        <Card flush>
            <LoadMore data="people">
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Contact</th>
                            <th>Status</th>
                            <th className="max-sm:hidden">Where</th>
                            <th className="max-sm:hidden">Started</th>
                        </tr>
                    </thead>
                    <tbody>
                        {people.data.map((enrollment) => (
                            <tr key={enrollment.id}>
                                <td>
                                    <button
                                        type="button"
                                        className="cursor-pointer border-0 bg-transparent p-0 text-left font-semibold text-ink hover:underline"
                                        onClick={() => setShown(enrollment.id)}
                                    >
                                        {enrollment.contact.email}
                                    </button>
                                </td>
                                <td>
                                    <Pill
                                        tone={
                                            { running: 'info', done: 'ok', left: 'neutral', failed: 'bad' }[
                                                enrollment.status
                                            ] as 'ok'
                                        }
                                    >
                                        {label(enrollment.status)}
                                    </Pill>
                                </td>
                                <td className="text-ink-muted max-sm:hidden">{where(enrollment)}</td>
                                <td className="whitespace-nowrap text-ink-muted max-sm:hidden">
                                    {dateTime(enrollment.started_at)}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </LoadMore>
            {people.data.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nobody yet.</p>}

            {person && (
                <Drawer
                    title={person.contact.email}
                    badge={<Pill status={person.status}>{label(person.status)}</Pill>}
                    onClose={() => setShown(null)}
                    footer={
                        <>
                            <Link href={`${contacts}/${person.contact.id}`} className="text-ui font-semibold">
                                See everything about them
                            </Link>
                            {person.status === 'running' && (
                                <Button
                                    variant="danger"
                                    onClick={() =>
                                        router.delete(`${path}/enrollments/${person.id}`, {
                                            preserveScroll: true,
                                            onSuccess: () => setShown(null),
                                        })
                                    }
                                >
                                    Take them out
                                </Button>
                            )}
                        </>
                    }
                >
                    <ol className="m-0 flex list-none flex-col gap-3 p-0 text-ui">
                        <Moment at={person.started_at} title="Started" />
                        {person.steps.map((step) => (
                            <Moment
                                key={step.id}
                                at={step.created_at}
                                title={names.get(step.step_id) ?? 'A step of an earlier version'}
                                detail={[outcomes[step.outcome], step.detail].filter(Boolean).join(': ')}
                            />
                        ))}
                        {person.wake_at && (
                            <Moment
                                at={person.wake_at}
                                title={where(person)}
                                detail={person.waiting_for ? 'At the latest' : ''}
                            />
                        )}
                        {person.finished_at && (
                            <Moment at={person.finished_at} title={label(person.status)} detail={where(person)} />
                        )}
                    </ol>
                </Drawer>
            )}
        </Card>
    );
}

export function Moment({ at, title, detail }: { at: string; title: React.ReactNode; detail?: React.ReactNode }) {
    return (
        <li className="flex items-baseline gap-3">
            <span className="w-28 flex-none text-xs text-ink-muted tabular-nums">{dateTime(at)}</span>
            <span className="min-w-0 flex-1">
                <b className="font-semibold">{title}</b>
                {detail && <span className="block break-words text-ink-muted">{detail}</span>}
            </span>
        </li>
    );
}
