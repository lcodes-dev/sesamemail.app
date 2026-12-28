import { describe } from '@/components/marketing/FilterEditor';
import type { IconName } from '@/components/ui/Icon';
import type {
    ApprovedEmail,
    AutomationFlow,
    AutomationStep,
    AutomationTrigger,
    ContactList,
    FilterOptions,
    StepCount,
    StepType,
    WaitUnit,
} from '@/types';

export const stepTypes: Record<StepType, { label: string; icon: IconName }> = {
    send: { label: 'Send email', icon: 'mail' },
    wait: { label: 'Wait', icon: 'clock' },
    wait_for: { label: 'Wait for an event', icon: 'events' },
    if: { label: 'Yes or no', icon: 'sort' },
    update: { label: 'Update contact', icon: 'person' },
    webhook: { label: 'Tell your app', icon: 'developers' },
    exit: { label: 'End here', icon: 'check' },
};

/** Puts the step after another one, or at the start of one of its branches. */
export type Place = { after: string } | { inside: string; side: 'yes' | 'no' } | 'start';

export function insert(steps: AutomationStep[], place: Place, step: AutomationStep): AutomationStep[] {
    if (place === 'start') {
        return [step, ...steps];
    }

    return steps.flatMap((current) => {
        const inner = {
            ...current,
            yes: current.yes && insert(current.yes, place, step),
            no: current.no && insert(current.no, place, step),
        };
        if ('inside' in place) {
            return current.id === place.inside
                ? [{ ...inner, [place.side]: [step, ...(inner[place.side] ?? [])] }]
                : [inner];
        }

        return current.id === place.after ? [inner, step] : [inner];
    });
}

/** Changes one step wherever it is. Null takes it out, with everything on its branches. */
export function change(steps: AutomationStep[], id: string, step: AutomationStep | null): AutomationStep[] {
    return steps.flatMap((current) => {
        if (current.id === id) {
            return step ? [step] : [];
        }

        return [
            {
                ...current,
                yes: current.yes && change(current.yes, id, step),
                no: current.no && change(current.no, id, step),
            },
        ];
    });
}

/** Swaps a step with the one before or after it on the same branch. */
export function move(steps: AutomationStep[], id: string, by: -1 | 1): AutomationStep[] {
    const from = steps.findIndex((step) => step.id === id);
    if (from >= 0) {
        const to = from + by;

        return to < 0 || to >= steps.length ? steps : steps.with(from, steps[to]).with(to, steps[from]);
    }

    return steps.map((step) => ({
        ...step,
        yes: step.yes && move(step.yes, id, by),
        no: step.no && move(step.no, id, by),
    }));
}

export function all(steps: AutomationStep[]): AutomationStep[] {
    return steps.flatMap((step) => [step, ...all(step.yes ?? []), ...all(step.no ?? [])]);
}

export function newStep(type: StepType): AutomationStep {
    const id = crypto.randomUUID().slice(0, 8);
    const starts: Partial<Record<StepType, Partial<AutomationStep>>> = {
        wait: { amount: 1, unit: 'days' },
        wait_for: { event: '', amount: 3, unit: 'days' },
        if: { filter: { match: 'all', conditions: [{ field: 'opened', op: 'within_days', value: 7 }] } },
    };

    return { id, type, ...starts[type] };
}

const units: Record<WaitUnit, string> = { minutes: 'minute', hours: 'hour', days: 'day' };

export function duration(step: AutomationStep) {
    const amount = step.amount ?? 0;

    return `${amount} ${units[step.unit ?? 'days']}${amount === 1 ? '' : 's'}`;
}

export function nameOf(step: AutomationStep) {
    return step.name || stepTypes[step.type].label;
}

export function summary(step: AutomationStep, emails: ApprovedEmail[], filters: FilterOptions): string {
    switch (step.type) {
        case 'send': {
            const email = emails.find(({ version_id }) => version_id === step.template_version_id);

            return email ? step.subject || email.subject : 'Pick an email';
        }
        case 'wait':
            return [
                step.amount ? duration(step) : '',
                step.at ? `${step.amount ? 'then ' : ''}until ${step.at}` : '',
                step.weekdays ? 'on a weekday' : '',
            ]
                .filter(Boolean)
                .join(', ');
        case 'wait_for':
            return step.event ? `${step.event}, up to ${duration(step)}` : 'Name the event';
        case 'if':
            return step.last_email
                ? `Did they ${step.last_email} the last email?`
                : (step.filter?.conditions ?? [])
                      .map((condition) => describe(condition, filters))
                      .join(step.filter?.match === 'any' ? ' or ' : ' and ');
        case 'update': {
            const changes = [...Object.keys(step.set ?? {}), ...(step.unset ?? [])];
            const parts = [
                changes.join(', '),
                step.leave ? 'leave the list' : '',
                step.join_id ? 'ask to join a list' : '',
            ];

            return parts.filter(Boolean).join(', ') || 'Pick what to change';
        }
        case 'webhook':
            return step.endpoint_id ? 'Sends a webhook' : 'Pick an endpoint';
        case 'exit':
            return 'They’re done';
    }
}

/** What people did at a step so far, or "". */
export function counted(step: AutomationStep, count: StepCount | undefined): string {
    if (!count) {
        return '';
    }
    const parts: [number, string][] = {
        send: [
            [count.sent, 'sent'],
            [count.opened, 'opened'],
            [count.clicked, 'clicked'],
            [count.not_sent, 'not sent'],
        ] as [number, string][],
        wait_for: [
            [count.yes, 'yes'],
            [count.no, 'no'],
        ] as [number, string][],
        if: [
            [count.yes, 'yes'],
            [count.no, 'no'],
        ] as [number, string][],
    }[step.type as string] ?? [[count.done, 'done']];

    return [...parts, [count.waiting, step.type === 'wait_for' ? 'waiting' : 'on their way'] as [number, string]]
        .filter(([amount]) => amount > 0)
        .map(([amount, what]) => `${amount.toLocaleString('en')} ${what}`)
        .join(' · ');
}

export function triggerSummary(trigger: AutomationTrigger, list?: Pick<ContactList, 'name'> | null) {
    if (trigger.type === 'joined') {
        return `Somebody joins ${list?.name ?? 'the list'}`;
    }
    if (trigger.type === 'api') {
        return 'Your app starts it';
    }
    const where = Object.entries(trigger.where ?? {}).map(([name, value]) => `${name} is ${value}`);

    return trigger.event ? [trigger.event, ...where].join(', ') : 'Name the event';
}

export function entrySummary({ entry }: AutomationFlow) {
    return {
        once: 'Once',
        again: 'Every time it starts',
        after_days: `Again after ${entry.days ?? 0} days`,
    }[entry.rule];
}
