import { Link, router } from '@inertiajs/react';

import Icon, { type IconName } from '@/components/ui/Icon';
import { useWorkspace } from '@/lib/hooks';
import type { AutomationRecipe } from '@/types';

const looks: Record<string, { icon: IconName; tone: string }> = {
    welcome: { icon: 'user-plus', tone: 'bg-(--section-audience)' },
    trial: { icon: 'clock', tone: 'bg-(--section-campaigns)' },
    win_back: { icon: 'undo', tone: 'bg-(--section-inbox)' },
    blank: { icon: 'plus', tone: 'bg-fill text-ink' },
};

/** Makes the automation and opens it. */
export function useStart() {
    const { base } = useWorkspace();

    return (recipe: string, listID?: string) =>
        router.post(`${base}/automations`, {
            recipe,
            list_id: listID ?? null,
            time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        });
}

/** What a new automation can start from. */
export default function Recipes({ recipes }: { recipes: AutomationRecipe[] }) {
    const { base } = useWorkspace();
    const start = useStart();
    const card =
        'flex min-h-[116px] cursor-pointer items-center gap-4 rounded-card border border-line bg-surface p-5 text-left text-ink no-underline shadow-card hover:bg-fill hover:no-underline';
    const inside = ({ key, name, description }: AutomationRecipe) => (
        <>
            <span className={`seed grid size-[52px] flex-none place-items-center text-bubble-ink ${looks[key]?.tone}`}>
                <Icon name={looks[key]?.icon ?? 'automations'} className="size-6" />
            </span>
            <span>
                <b className="block font-display text-base font-bold">{name}</b>
                <span className="text-ui text-ink-muted">{description}</span>
            </span>
        </>
    );

    return (
        <div className="grid gap-3 sm:grid-cols-2">
            {recipes.map((recipe) =>
                recipe.key === 'blank' ? (
                    <button key={recipe.key} type="button" className={card} onClick={() => start(recipe.key)}>
                        {inside(recipe)}
                    </button>
                ) : (
                    <Link
                        key={recipe.key}
                        href={`${base}/automations/create`}
                        data={{ recipe: recipe.key }}
                        className={card}
                    >
                        {inside(recipe)}
                    </Link>
                ),
            )}
        </div>
    );
}
