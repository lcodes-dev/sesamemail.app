import { useHttp } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';
import type { AudienceFilter, FilterCondition, FilterOptions } from '@/types';

type Kind = 'text' | 'choice' | 'date' | 'did' | 'campaign' | 'list' | 'attribute';

const fields: Record<string, { label: string; kind: Kind }> = {
    engaged: { label: 'Opened, clicked or replied', kind: 'did' },
    opened: { label: 'Opened', kind: 'did' },
    clicked: { label: 'Clicked', kind: 'did' },
    replied: { label: 'Replied', kind: 'did' },
    campaign: { label: 'A campaign', kind: 'campaign' },
    subscribed_at: { label: 'Subscribed', kind: 'date' },
    created_at: { label: 'Added to Sesame', kind: 'date' },
    provider: { label: 'Mailbox provider', kind: 'choice' },
    domain: { label: 'Email domain', kind: 'text' },
    email: { label: 'Email', kind: 'text' },
    name: { label: 'Name', kind: 'text' },
    list: { label: 'Another list', kind: 'list' },
};

const comparisons: Record<Kind, Record<string, string>> = {
    text: {
        is: 'is',
        is_not: 'isn’t',
        contains: 'contains',
        not_contains: 'doesn’t contain',
        ends_with: 'ends with',
        in: 'is one of',
        exists: 'is filled in',
        not_exists: 'is empty',
    },
    choice: { is: 'is', is_not: 'isn’t' },
    date: {
        within_days: 'in the last … days',
        not_within_days: 'more than … days ago',
        after: 'after',
        before: 'before',
    },
    did: { within_days: 'in the last … days', not_within_days: 'not in the last … days', ever: 'ever', never: 'never' },
    campaign: {
        received: 'was sent',
        opened: 'was opened',
        clicked: 'was clicked',
        not_opened: 'was sent, not opened',
        not_clicked: 'was sent, not clicked',
        not_received: 'wasn’t sent',
    },
    list: { is: 'is on', is_not: 'isn’t on' },
    attribute: {
        is: 'is',
        is_not: 'isn’t',
        contains: 'contains',
        in: 'is one of',
        more_than: 'is more than',
        less_than: 'is less than',
        after: 'is after',
        before: 'is before',
        exists: 'is filled in',
        not_exists: 'is empty',
    },
};

const valueless = ['exists', 'not_exists', 'ever', 'never'];

/** Ready-made filters a new segment can start from. */
export const starters: { name: string; filter: AudienceFilter }[] = [
    {
        name: 'Active in the last 90 days',
        filter: { match: 'all', conditions: [{ field: 'engaged', op: 'within_days', value: 90 }] },
    },
    {
        name: 'Inactive',
        filter: { match: 'all', conditions: [{ field: 'engaged', op: 'not_within_days', value: 90 }] },
    },
    {
        name: 'New this month',
        filter: { match: 'all', conditions: [{ field: 'subscribed_at', op: 'within_days', value: 30 }] },
    },
    { name: 'Gmail users', filter: { match: 'all', conditions: [{ field: 'provider', op: 'is', value: 'google' }] } },
];

export const blank: AudienceFilter = { match: 'all', conditions: [{ field: 'engaged', op: 'within_days', value: 30 }] };

const kindOf = (field: string): Kind =>
    field.startsWith('attribute.') ? 'attribute' : field.startsWith('event.') ? 'did' : (fields[field]?.kind ?? 'text');

/** A condition in words, such as "plan is pro". */
export function describe({ field, op, value }: FilterCondition, options: FilterOptions) {
    const name = fields[field]?.label ?? field.replace(/^(attribute|event)\./, '');
    const compared = comparisons[kindOf(field)][op] ?? op;
    if (valueless.includes(op)) {
        return `${name} ${compared}`;
    }
    if (compared.includes('…')) {
        return `${name} ${compared.replace('…', String(value ?? ''))}`;
    }
    const known = [...options.campaigns, ...options.lists].find(({ id }) => id === value)?.name;

    return `${name} ${compared} ${known ?? (field === 'provider' ? label(String(value)) : String(value ?? ''))}`;
}

function startingValue(kind: Kind, op: string, options: FilterOptions) {
    if (valueless.includes(op)) {
        return undefined;
    }
    if (op.endsWith('within_days')) {
        return 30;
    }

    return (
        { choice: 'google', campaign: options.campaigns[0]?.id ?? '', list: options.lists[0]?.id ?? '' }[
            kind as string
        ] ?? ''
    );
}

const control =
    'h-9 min-w-0 cursor-pointer rounded-lg border border-line bg-surface px-2 text-ui outline-none focus:border-primary';

export default function FilterEditor({
    filter,
    options,
    onChange,
}: {
    filter: AudienceFilter;
    options: FilterOptions;
    onChange: (filter: AudienceFilter) => void;
}) {
    const setCondition = (index: number, condition: FilterCondition) =>
        onChange({ ...filter, conditions: filter.conditions.map((old, at) => (at === index ? condition : old)) });
    const pick = (index: number, field: string) => {
        const kind = kindOf(field);
        const op = Object.keys(comparisons[kind])[0];
        setCondition(index, { field, op, value: startingValue(kind, op, options) });
    };
    const compare = (index: number, condition: FilterCondition, op: string) => {
        const daily = (name: string) => name.endsWith('within_days');
        const keeps = !valueless.includes(op) && condition.value !== undefined && daily(op) === daily(condition.op);
        setCondition(index, {
            ...condition,
            op,
            value: keeps ? condition.value : startingValue(kindOf(condition.field), op, options),
        });
    };

    return (
        <div className="flex flex-col gap-2">
            {filter.conditions.length > 1 && (
                <label className="flex items-center gap-2 text-ui">
                    People who match
                    <select
                        aria-label="How conditions combine"
                        className={control}
                        value={filter.match}
                        onChange={(event) => onChange({ ...filter, match: event.target.value as 'all' | 'any' })}
                    >
                        <option value="all">all of these</option>
                        <option value="any">any of these</option>
                    </select>
                </label>
            )}
            {filter.conditions.map((condition, index) => {
                const kind = kindOf(condition.field);

                return (
                    // Conditions have no identity of their own, and are only added at the end.
                    // eslint-disable-next-line react/no-array-index-key
                    <div key={index} className="flex items-start gap-1.5">
                        <div className="grid min-w-0 flex-1 grid-cols-2 gap-1.5">
                            <select
                                aria-label="Filter by"
                                className={control}
                                value={condition.field}
                                onChange={(event) => pick(index, event.target.value)}
                            >
                                {Object.entries(fields)
                                    .filter(([field]) => field !== 'campaign' || options.campaigns.length > 0)
                                    .map(([field, { label }]) => (
                                        <option key={field} value={field}>
                                            {label}
                                        </option>
                                    ))}
                                {options.attributes.length > 0 && (
                                    <optgroup label="Your own fields">
                                        {options.attributes.map((name) => (
                                            <option key={name} value={`attribute.${name}`}>
                                                {name}
                                            </option>
                                        ))}
                                    </optgroup>
                                )}
                                {options.events.length > 0 && (
                                    <optgroup label="Events from your app">
                                        {options.events.map((name) => (
                                            <option key={name} value={`event.${name}`}>
                                                {name}
                                            </option>
                                        ))}
                                    </optgroup>
                                )}
                            </select>
                            <select
                                aria-label="Comparison"
                                className={control}
                                value={condition.op}
                                onChange={(event) => compare(index, condition, event.target.value)}
                            >
                                {Object.entries(comparisons[kind]).map(([op, name]) => (
                                    <option key={op} value={op}>
                                        {name}
                                    </option>
                                ))}
                            </select>
                            {!valueless.includes(condition.op) && (
                                <div className="col-span-2 flex">
                                    <Value
                                        kind={kind}
                                        condition={condition}
                                        options={options}
                                        onChange={(value) => setCondition(index, { ...condition, value })}
                                    />
                                </div>
                            )}
                        </div>
                        {filter.conditions.length > 1 && (
                            <button
                                type="button"
                                aria-label="Remove condition"
                                className="grid size-9 flex-none cursor-pointer place-items-center rounded-lg border-0 bg-transparent text-ink-muted hover:bg-fill"
                                onClick={() =>
                                    onChange({
                                        ...filter,
                                        conditions: filter.conditions.filter((_, at) => at !== index),
                                    })
                                }
                            >
                                <Icon name="close" className="size-4" />
                            </button>
                        )}
                    </div>
                );
            })}
            <div>
                <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onChange({ ...filter, conditions: [...filter.conditions, blank.conditions[0]] })}
                >
                    Add condition
                </Button>
            </div>
        </div>
    );
}

function Value({
    kind,
    condition,
    options,
    onChange,
}: {
    kind: Kind;
    condition: FilterCondition;
    options: FilterOptions;
    onChange: (value: string | number) => void;
}) {
    const value = Array.isArray(condition.value) ? condition.value.join(', ') : (condition.value ?? '');
    const choices: { id: string; name: string }[] | null =
        kind === 'campaign'
            ? options.campaigns
            : kind === 'list'
              ? options.lists
              : kind === 'choice'
                ? options.providers.map((id) => ({ id, name: label(id) }))
                : null;

    if (choices) {
        return (
            <select
                aria-label="Value"
                className={`${control} flex-1`}
                value={value}
                onChange={(event) => onChange(event.target.value)}
            >
                {choices.map((choice) => (
                    <option key={choice.id} value={choice.id}>
                        {choice.name}
                    </option>
                ))}
            </select>
        );
    }
    if (condition.op.endsWith('within_days')) {
        return (
            <label className="flex items-center gap-2 text-ui text-ink-muted">
                <input
                    type="number"
                    min={1}
                    max={3650}
                    aria-label="Days"
                    className={`${control} w-24`}
                    value={value}
                    onChange={(event) => onChange(event.target.value === '' ? '' : Number(event.target.value))}
                />
                days
            </label>
        );
    }

    return (
        <input
            type={condition.op === 'before' || condition.op === 'after' ? 'date' : 'text'}
            aria-label="Value"
            placeholder={condition.op === 'in' ? 'One, two, three' : undefined}
            className={`${control} flex-1 cursor-text`}
            value={value}
            onChange={(event) => onChange(event.target.value)}
        />
    );
}

export interface FilterPreview {
    count: number;
    inactive: number;
    providers: Record<string, number>;
    sample: { id: string; email: string; name: string | null }[];
}

/** Counts who a filter reaches, a moment after the last change. */
export function useFilterPreview(listId: string, filter: AudienceFilter | null) {
    const { base } = useWorkspace();
    const http = useHttp<{ filter: AudienceFilter | null }, FilterPreview>({ filter });
    const [preview, setPreview] = useState<FilterPreview | null>(null);
    const [problem, setProblem] = useState<string | null>(null);
    const key = listId === '' ? '' : JSON.stringify([listId, filter]);

    const count = useEffectEvent(() => {
        http.transform(() => ({ filter }));
        http.post(`${base}/contact-lists/${listId}/segment-previews`, {
            onSuccess: (response) => {
                setPreview(response);
                setProblem(null);
            },
            onError: (errors) => {
                setPreview(null);
                setProblem(Object.values(errors)[0] ?? null);
            },
        }).catch(() => undefined);
    });

    useEffect(() => {
        if (key === '') {
            return;
        }
        const timer = setTimeout(count, 400);

        return () => clearTimeout(timer);
    }, [key]);

    return { preview, problem, counting: http.processing };
}

export function FilterCount({ preview, problem }: Pick<ReturnType<typeof useFilterPreview>, 'preview' | 'problem'>) {
    if (problem) {
        return <span className="text-ui text-ink-muted">{problem}</span>;
    }
    if (!preview) {
        return <span className="text-ui text-ink-muted">Counting…</span>;
    }

    return (
        <span className="text-ui">
            <b className="tabular-nums">{number(preview.count)}</b> {preview.count === 1 ? 'person' : 'people'}
        </span>
    );
}
