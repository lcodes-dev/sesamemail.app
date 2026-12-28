import Button from '@/components/ui/Button';
import Tabs from '@/components/ui/Tabs';
import { number, people as peopleOf } from '@/lib/format';
import type { SubjectTest } from '@/types';

const waits = [1, 2, 4, 8, 12, 24, 48];
const enough = { opens: 750, clicks: 5000 };

export function subjectTestValue(test: SubjectTest | null) {
    return test ? `${test.subjects.length} subject lines` : 'Off';
}

export default function SubjectTestEditor({
    test,
    subject,
    people,
    onChange,
}: {
    test: SubjectTest | null;
    subject: string;
    people: number;
    onChange: (test: SubjectTest | null) => void;
}) {
    const testers = test ? enough[test.by] * test.subjects.length : 0;
    const everyone = testers * 2 > people;

    return (
        <>
            <Tabs
                fullWidth
                options={{ off: 'One subject', on: 'Compare subjects' }}
                value={test ? 'on' : 'off'}
                onChange={(choice) =>
                    onChange(choice === 'on' ? { subjects: [subject, ''], hours: 4, by: 'opens' } : null)
                }
            />
            {test && (
                <>
                    {test.subjects.map((line, index) => (
                        <input
                            key={index}
                            aria-label={`Subject ${index + 1}`}
                            placeholder={`Subject ${index + 1}`}
                            value={line}
                            maxLength={998}
                            onChange={(event) =>
                                onChange({ ...test, subjects: test.subjects.with(index, event.target.value) })
                            }
                            className="h-10 rounded-control border border-line bg-surface px-3 text-ui outline-none focus:border-primary"
                        />
                    ))}
                    <span className="flex gap-2">
                        {test.subjects.length < 3 && (
                            <Button
                                type="button"
                                variant="secondary"
                                onClick={() => onChange({ ...test, subjects: [...test.subjects, ''] })}
                            >
                                Add a third
                            </Button>
                        )}
                        {test.subjects.length > 2 && (
                            <Button
                                type="button"
                                variant="secondary"
                                onClick={() => onChange({ ...test, subjects: test.subjects.slice(0, 2) })}
                            >
                                Remove the third
                            </Button>
                        )}
                    </span>
                    {everyone ? (
                        <span className="text-xs text-ink-muted">
                            {peopleOf(people)} {people === 1 ? 'is' : 'are'} too few to pick a winner first, so the
                            subjects are split evenly and you see which did better.
                        </span>
                    ) : (
                        <>
                            <span className="flex flex-wrap items-center gap-2 text-ui">
                                The one with most
                                <select
                                    aria-label="Winner has most"
                                    value={test.by}
                                    onChange={(event) =>
                                        onChange({ ...test, by: event.target.value as SubjectTest['by'] })
                                    }
                                    className="h-9 rounded-control border border-line bg-surface px-2 font-semibold"
                                >
                                    <option value="opens">opens</option>
                                    <option value="clicks">clicks</option>
                                </select>
                                after
                                <select
                                    aria-label="Test length"
                                    value={test.hours}
                                    onChange={(event) => onChange({ ...test, hours: Number(event.target.value) })}
                                    className="h-9 rounded-control border border-line bg-surface px-2 font-semibold"
                                >
                                    {waits.map((hours) => (
                                        <option key={hours} value={hours}>
                                            {hours} {hours === 1 ? 'hour' : 'hours'}
                                        </option>
                                    ))}
                                </select>
                                wins
                            </span>
                            <span className="text-xs text-ink-muted">
                                {number(testers)} people get the test. The other {number(people - testers)}{' '}
                                {people - testers === 1 ? 'gets' : 'get'} the winner, or the first subject if it’s too
                                close to call.
                            </span>
                        </>
                    )}
                </>
            )}
        </>
    );
}
