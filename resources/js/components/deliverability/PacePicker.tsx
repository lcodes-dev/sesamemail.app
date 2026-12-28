import { dateDay, number } from '@/lib/format';
import { label } from '@/lib/labels';
import type { ChosenPace, Pace, PaceName, Paces, Reached } from '@/types';

export const paceNames: Record<PaceName, string> = {
    conservative: 'Careful',
    moderate: 'Normal',
    aggressive: 'Fast',
    custom: 'My own numbers',
};

const about: Record<PaceName, string> = {
    conservative: 'New domain, or trouble before',
    moderate: 'Never sent newsletters',
    aggressive: 'People already get newsletters from it',
    custom: 'Set each provider',
};

/** The providers to show when no campaign says who gets it. */
const usual = ['google', 'microsoft', 'yahoo', 'other'].map((provider) => ({ provider }));

/** The same speed with the two numbers people set: how it starts and how much it grows each day. */
function simple(pace: Pace): Pace {
    return {
        start: pace.start,
        starts: pace.starts,
        growth: Math.round(pace.growth ** (1 / pace.every) * 100) / 100,
        every: 1,
        max: 0,
    };
}

/** How fast a sender's campaigns grow at each provider, and what that means for the campaign at hand. */
export default function PacePicker({
    paces,
    pace,
    sender,
    reached,
    canDiffer = false,
    onChange,
}: {
    paces: Paces;
    pace: ChosenPace;
    sender: string;
    reached?: Reached[];
    /** Whether this campaign alone may go at another pace than the rest of its sender's. */
    canDiffer?: boolean;
    onChange: (pace: ChosenPace) => void;
}) {
    const own = pace.name === 'custom';
    const numbers = own && pace.custom ? simple(pace.custom) : null;
    const rows: (Partial<Reached> & { provider: string })[] = reached ?? usual;
    const startAt = (from: Pace, provider: string) => from.starts?.[provider] ?? from.start;
    const set = (changes: Partial<Pace>) => numbers && onChange({ ...pace, custom: { ...numbers, ...changes } });
    // Where each provider stands today, so that own numbers start from what happens anyway.
    const startsNow = reached && Object.fromEntries(reached.map((row) => [row.provider, Math.max(1, row.first_day)]));
    const pick = (name: PaceName) =>
        onChange(
            name === 'custom'
                ? {
                      name,
                      custom: pace.custom
                          ? simple(pace.custom)
                          : { ...simple(paces[pace.name as keyof Paces]), starts: startsNow },
                      for_sender: true,
                  }
                : { ...pace, name },
        );
    const fastest = paces.aggressive.growth ** (1 / paces.aggressive.every);
    const risky =
        numbers &&
        (numbers.growth > fastest || rows.some((row) => startAt(numbers, row.provider) > paces.aggressive.start));

    return (
        <>
            <div
                role="radiogroup"
                aria-label="Warm-up pace"
                className="grid grid-cols-[1fr_1fr_1fr_1.6fr] gap-1 rounded-control bg-page p-1"
            >
                {(Object.keys(paceNames) as PaceName[]).map((name) => (
                    <button
                        key={name}
                        type="button"
                        role="radio"
                        aria-checked={name === pace.name}
                        onClick={() => name !== pace.name && pick(name)}
                        className={`h-8 cursor-pointer rounded-lg border-0 px-1 text-ui font-semibold whitespace-nowrap ${name === pace.name ? 'bg-fill text-ink shadow-card' : 'bg-transparent text-ink-muted'}`}
                    >
                        {paceNames[name]}
                    </button>
                ))}
            </div>
            <span className="text-ui text-ink-muted">{about[pace.name]}</span>

            <table className="w-full table-fixed text-right text-ui tabular-nums [&_td]:py-1">
                <thead>
                    <tr className="text-xs text-ink-muted">
                        <th className="w-[34%] text-left font-normal">Provider</th>
                        {reached && <th className="font-normal">People</th>}
                        <th className="font-normal">First day</th>
                        {reached && <th className="font-normal">Done by</th>}
                    </tr>
                </thead>
                <tbody>
                    {rows.map((row) => (
                        <tr key={row.provider}>
                            <td className="truncate text-left font-semibold">{label(row.provider)}</td>
                            {reached && <td>{number(row.people ?? 0)}</td>}
                            <td>
                                {numbers ? (
                                    <input
                                        type="number"
                                        inputMode="numeric"
                                        min={1}
                                        aria-label={`${label(row.provider)}, first day`}
                                        value={startAt(numbers, row.provider) || ''}
                                        onChange={(event) =>
                                            set({
                                                starts: {
                                                    ...numbers.starts,
                                                    [row.provider]: Number(event.target.value),
                                                },
                                            })
                                        }
                                        className={smallInput + ' w-[68px]'}
                                    />
                                ) : (
                                    number(row.first_day ?? startAt(paces[pace.name as keyof Paces], row.provider))
                                )}
                            </td>
                            {reached && <td>{row.done_by ? dateDay(row.done_by) : 'Too long'}</td>}
                        </tr>
                    ))}
                </tbody>
            </table>
            {numbers && (
                <label className="flex items-center gap-1.5 text-ui">
                    Then grow by
                    <input
                        type="number"
                        inputMode="numeric"
                        min={0}
                        max={900}
                        value={Math.round((numbers.growth - 1) * 100)}
                        onChange={(event) => set({ growth: 1 + Number(event.target.value) / 100 })}
                        className={smallInput + ' w-14'}
                    />
                    % a day
                </label>
            )}
            {risky && (
                <span className="text-ui text-warn">
                    That’s faster than Fast. Providers may delay or refuse your email.
                </span>
            )}
            <span className="text-ui text-ink-muted">
                {pace.for_sender ? `Used for every campaign from ${sender}.` : 'Used for this campaign only.'}
                {canDiffer && !own && (
                    <button
                        type="button"
                        onClick={() => onChange({ ...pace, for_sender: !pace.for_sender })}
                        className="ml-1.5 cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                    >
                        {pace.for_sender ? 'Only this one' : 'Every campaign'}
                    </button>
                )}
            </span>
        </>
    );
}

const smallInput =
    'h-7 rounded-md border border-line bg-page px-1.5 text-right text-ui outline-none focus:border-primary focus:font-semibold';
