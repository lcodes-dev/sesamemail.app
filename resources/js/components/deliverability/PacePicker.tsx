import Field from '@/components/ui/Field';
import Info from '@/components/ui/Info';
import RadioCards from '@/components/ui/RadioCards';
import { number } from '@/lib/format';
import type { ChosenPace, Pace, PaceName, Paces } from '@/types';

export const paceNames: Record<PaceName, string> = {
    conservative: 'Conservative',
    moderate: 'Moderate',
    aggressive: 'Aggressive',
    custom: 'Custom',
};

const about = {
    conservative: 'For a new domain, or one that had trouble before',
    moderate: 'For a domain that never sent newsletters',
    aggressive: 'For a domain people already get newsletters from',
};

/** The most emails a provider gets on a day of the warm-up, when every day sends as much as it may. */
function onDay(pace: Pace, day: number) {
    let limit = pace.start;
    for (let passed = pace.every; passed < day; passed += pace.every) {
        limit = Math.floor(limit * pace.growth);
    }

    return pace.max > 0 ? Math.min(limit, pace.max) : limit;
}

const short = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });

export function PaceInfo({ paces }: { paces: Paces }) {
    return (
        <>
            <span>
                Gmail, Outlook and the others distrust a sender whose volume jumps, so each one gets a little more every
                day. These are emails a day, for each of them.
            </span>
            <table className="w-full text-right text-xs tabular-nums [&_td]:py-0.5">
                <thead>
                    <tr className="text-ink-muted">
                        <th className="text-left font-semibold">Day</th>
                        {[1, 3, 7, 14, 21].map((day) => (
                            <th key={day} className="font-semibold">
                                {day}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {(['conservative', 'moderate', 'aggressive'] as const).map((name) => (
                        <tr key={name}>
                            <td className="text-left">{paceNames[name]}</td>
                            {[1, 3, 7, 14, 21].map((day) => (
                                <td key={day}>{short.format(onDay(paces[name], day))}</td>
                            ))}
                        </tr>
                    ))}
                </tbody>
            </table>
        </>
    );
}

export default function PacePicker({
    paces,
    pace,
    onChange,
}: {
    paces: Paces;
    pace: ChosenPace;
    onChange: (pace: ChosenPace) => void;
}) {
    const custom = pace.custom ?? paces.moderate;
    const set = (values: Partial<Pace>) => onChange({ ...pace, custom: { ...custom, ...values } });
    const faster =
        custom.start > paces.aggressive.start || custom.growth ** (1 / custom.every) > paces.aggressive.growth;

    return (
        <>
            <RadioCards
                name="pace"
                value={pace.name}
                onChange={(name) => onChange({ ...pace, name, custom: name === 'custom' ? custom : null })}
                options={[
                    ...(['conservative', 'moderate', 'aggressive'] as const).map((name) => ({
                        value: name as PaceName,
                        title: paceNames[name],
                        description: about[name],
                    })),
                    { value: 'custom' as PaceName, title: 'Custom' },
                ]}
            />
            {pace.name === 'custom' && (
                <>
                    <div className="grid grid-cols-2 gap-2">
                        <Field
                            label="First day"
                            type="number"
                            min={1}
                            value={custom.start}
                            onChange={(event) => set({ start: Number(event.target.value) })}
                        />
                        <Field
                            label="Times more"
                            type="number"
                            min={1}
                            max={10}
                            step={0.1}
                            value={custom.growth}
                            onChange={(event) => set({ growth: Number(event.target.value) })}
                        />
                        <Field
                            label="Every … days"
                            type="number"
                            min={1}
                            max={30}
                            value={custom.every}
                            onChange={(event) => set({ every: Number(event.target.value) })}
                        />
                        <Field
                            label="At most a day"
                            type="number"
                            min={0}
                            placeholder="No limit"
                            value={custom.max || ''}
                            onChange={(event) => set({ max: Number(event.target.value) })}
                        />
                    </div>
                    <span className={`text-xs ${faster ? 'text-warn' : 'text-ink-muted'}`}>
                        {faster
                            ? 'Faster than Aggressive. Providers may start to delay or refuse your mail.'
                            : `${number(onDay(custom, 7))} emails a day for each provider after a week.`}
                    </span>
                </>
            )}
        </>
    );
}

export function AboutPaces({ paces }: { paces: Paces }) {
    return (
        <Info label="Warm-up">
            <PaceInfo paces={paces} />
        </Info>
    );
}
