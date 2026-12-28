import { usePage } from '@inertiajs/react';
import { useState } from 'react';

import Recipes, { useStart } from '@/components/automations/Recipes';
import CreateList from '@/components/marketing/CreateList';
import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import PageHeader from '@/components/ui/PageHeader';
import Select from '@/components/ui/Select';
import { useToast } from '@/components/ui/Toast';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { AutomationRecipe, ContactList, MemberCounts, SenderOption } from '@/types';

interface Props {
    recipes: AutomationRecipe[];
    /** The one picked, or "". */
    recipe: string;
    /** Whether the customer's app has reported the recipe's event yet. */
    arrived: boolean;
    lists: ContactList[];
    counts: MemberCounts[];
    senders: SenderOption[];
}

export default function Create({ recipes, recipe: key, arrived, lists, counts, senders }: Props) {
    const { base } = useWorkspace();
    const recipe = recipes.find((recipe) => recipe.key === key);
    const [told, setTold] = useState(false);
    const start = useStart();
    const parent = { label: 'Automations', href: `${base}/automations` };

    if (!recipe) {
        return (
            <AppLayout title="New automation" parent={parent}>
                <PageHeader
                    title="New automation"
                    description="Pick what it’s for. Nothing is sent until you turn it on."
                />
                <Recipes recipes={recipes} />
            </AppLayout>
        );
    }
    const asksEvent = recipe.event !== '' && !told;

    return (
        <AppLayout title={recipe.name} parent={parent}>
            <div className={`mx-auto flex flex-col gap-4 ${asksEvent ? 'max-w-[640px]' : 'max-w-[560px]'}`}>
                <h1 className="m-0">{recipe.name}</h1>
                {asksEvent ? (
                    <TellUs
                        recipe={recipe}
                        arrived={arrived}
                        onDone={() => (recipe.kind === 'marketing' ? setTold(true) : start(recipe.key))}
                    />
                ) : (
                    <PickList
                        lists={lists}
                        counts={counts}
                        senders={senders}
                        onPick={(list) => start(recipe.key, list)}
                    />
                )}
            </div>
        </AppLayout>
    );
}

const card = 'flex flex-col gap-4 rounded-card border border-line bg-surface p-5 shadow-card';

function PickList({
    lists,
    counts,
    senders,
    onPick,
}: Pick<Props, 'lists' | 'counts' | 'senders'> & { onPick: (list: string) => void }) {
    const [picked, setPicked] = useState(lists[0]?.id ?? '');
    const people = (id: string) => {
        const count = counts.find(({ list_id }) => list_id === id)?.subscribed ?? 0;

        return `${number(count)} ${count === 1 ? 'person' : 'people'}`;
    };

    return (
        <section className={card}>
            {lists.length > 0 && (
                <Select
                    label="Which list?"
                    options={lists.map(({ id, name }) => ({ value: id, label: `${name} · ${people(id)}` }))}
                    value={picked}
                    onChange={setPicked}
                />
            )}
            <CreateList senders={senders} startOpen={lists.length === 0} onCreated={setPicked} />
            <Button className="w-full" disabled={picked === ''} onClick={() => onPick(picked)}>
                Continue
            </Button>
        </section>
    );
}

const reasons: Record<string, string> = {
    trial_ending: 'when a trial is about to end. We’ll send the reminder right away.',
    subscription_cancelled: 'when somebody cancels. We’ll write to them a few weeks later.',
};

/** Shows how the customer's app reports the event, and waits for the first one. */
function TellUs({ recipe, arrived, onDone }: { recipe: AutomationRecipe; arrived: boolean; onDone: () => void }) {
    const { base } = useWorkspace();
    const { public_url } = usePage().props;
    usePollWhile(!arrived, 3000, ['arrived']);
    const url = `${public_url}/v1/events`;
    const body = `{ "email": "ana@example.com", "name": "${recipe.event}" }`;

    return (
        <section className={card}>
            <div>
                <h2 className="m-0 text-lg">Your app tells us when</h2>
                <p className="mt-1 mb-0 text-ink-muted">Send this event {reasons[recipe.event]}</p>
            </div>
            <span className="flex items-center gap-2">
                <code className="rounded-md bg-fill px-2 py-1 font-mono text-ui">{recipe.event}</code>
                <Copy value={recipe.event} label="Copy the event’s name" />
            </span>
            <div className="relative rounded-control border border-line bg-fill">
                <pre className="m-0 overflow-x-auto p-3.5 pr-12 font-mono text-xs leading-5">
                    {`POST ${url}\n${body}`}
                </pre>
                <span className="absolute top-2 right-2">
                    <Copy
                        label="Copy as a command"
                        value={`curl ${url} -H "Authorization: Bearer YOUR_API_KEY" -H "Content-Type: application/json" -d '${body}'`}
                    />
                </span>
            </div>
            <p className="m-0 text-ui text-ink-muted">
                It needs an API key from <a href={`${base}/developers`}>Developers</a>.
            </p>
            {arrived ? (
                <span className="flex items-center gap-2 font-semibold text-ok" role="status">
                    <Icon name="check" className="size-4" />
                    The first event arrived
                </span>
            ) : (
                <span className="flex items-center gap-2 text-ink-muted" role="status">
                    <Icon name="refresh" className="size-4 animate-spin" />
                    Waiting for the first event…
                </span>
            )}
            <div className="flex items-center justify-end gap-4">
                {!arrived && (
                    <button
                        type="button"
                        onClick={onDone}
                        className="cursor-pointer border-0 bg-transparent p-0 text-ui font-semibold text-ink underline"
                    >
                        Continue without it
                    </button>
                )}
                <Button disabled={!arrived} onClick={onDone}>
                    Continue
                </Button>
            </div>
        </section>
    );
}

function Copy({ value, label }: { value: string; label: string }) {
    const toast = useToast();
    const copy = async () => {
        await navigator.clipboard.writeText(value);
        toast('Copied to clipboard');
    };

    return (
        <button
            type="button"
            aria-label={label}
            title={label}
            onClick={() => void copy()}
            className="grid size-8 cursor-pointer place-items-center rounded-lg border border-line bg-surface text-ink-muted hover:text-ink"
        >
            <Icon name="copy" className="size-3.5" />
        </button>
    );
}
