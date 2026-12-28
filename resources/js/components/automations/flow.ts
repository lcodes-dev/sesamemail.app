import { blank, describe } from '@/components/marketing/FilterEditor';
import type { IconName } from '@/components/ui/Icon';
import { number, plural } from '@/lib/format';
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
    send: { label: 'Send an email', icon: 'mail' },
    wait: { label: 'Wait', icon: 'clock' },
    if: { label: 'Yes or no', icon: 'split' },
    wait_for: { label: 'Wait for an event', icon: 'events' },
    update: { label: 'Update the contact', icon: 'person' },
    webhook: { label: 'Tell your app', icon: 'developers' },
    exit: { label: 'End here', icon: 'flag' },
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

export function newStep(type: StepType, afterEmail: boolean): AutomationStep {
    const id = crypto.randomUUID().slice(0, 8);
    const starts: Partial<Record<StepType, Partial<AutomationStep>>> = {
        wait: { amount: 3, unit: 'days', at: '09:00' },
        wait_for: { event: '', amount: 3, unit: 'days' },
        if: afterEmail ? { last_email: 'open', amount: 3, unit: 'days' } : { filter: blank },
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

/** A step in words. The email is the last one before it, when that's certain. */
export function titleOf(
    step: AutomationStep,
    { emails, filters, email }: { emails: ApprovedEmail[]; filters: FilterOptions; email: AutomationStep | null },
): string {
    switch (step.type) {
        case 'send':
            return `Send ${emailName(step, emails) ?? 'an email'}`;
        case 'wait':
            return [
                step.amount ? `Wait ${duration(step)}` : 'Wait',
                step.at ? `${step.amount ? ', ' : ' '}until ${clockTime(step.at)}` : '',
                step.weekdays ? ', on a weekday' : '',
            ].join('');
        case 'wait_for':
            return step.event ? `Wait for ${step.event}` : 'Wait for an event';
        case 'if': {
            const read = (email && emailName(email, emails)) ?? 'the last email';
            if (step.last_email) {
                return `${step.last_email === 'open' ? 'Opened' : 'Clicked in'} ${read}?`;
            }
            const conditions = (step.filter?.conditions ?? []).map((condition) => describe(condition, filters));

            return conditions.length > 0
                ? `${conditions.join(step.filter?.match === 'any' ? ' or ' : ' and ')}?`
                : 'Yes or no';
        }
        default:
            return stepTypes[step.type].label;
    }
}

function emailName(step: AutomationStep, emails: ApprovedEmail[]) {
    return step.name || emails.find(({ version_id }) => version_id === step.template_version_id)?.template;
}

const clockTime = (time: string) => time.replace(/^0/, '');

/** The quieter line under a step's title, or "". */
export function detailOf(step: AutomationStep, emails: ApprovedEmail[]): string {
    switch (step.type) {
        case 'send':
            return (
                step.subject ||
                (emails.find(({ version_id }) => version_id === step.template_version_id)?.subject ?? '')
            );
        case 'wait_for':
            return `Up to ${duration(step)}`;
        case 'if':
            return step.last_email && step.amount ? `Yes or no, after up to ${duration(step)}` : 'Yes or no';
        case 'update':
            return [
                [...Object.keys(step.set ?? {}), ...(step.unset ?? [])].join(', '),
                step.leave ? 'leave the list' : '',
                step.join_id ? 'ask to join a list' : '',
            ]
                .filter(Boolean)
                .join(', ');
        default:
            return '';
    }
}

/** What people did at a step so far, or "". People in a wait are counted at the step they go on to. */
export function counted(step: AutomationStep, next: AutomationStep | null, counts: StepCount[]): string {
    const at = (id?: string) => counts.find((count) => count.step_id === id);
    const count = at(step.id);
    const parts: [number, string][] = [];
    switch (step.type) {
        case 'send':
            parts.push([count?.sent ?? 0, 'sent'], [count?.not_sent ?? 0, 'not sent']);
            break;
        case 'wait': {
            const waitsItself = next?.type === 'wait_for' || next?.type === 'if';
            parts.push([waitsItself ? 0 : (at(next?.id)?.waiting ?? 0), 'waiting']);
            break;
        }
        case 'wait_for':
        case 'if':
            parts.push([count?.waiting ?? 0, 'waiting']);
            break;
        default:
            parts.push([count?.done ?? 0, 'done']);
    }
    const words = parts
        .filter(([amount]) => amount > 0)
        .map(([amount, what]) => `${number(amount)} ${what}`.replaceAll(' ', '\u00a0'));
    if (step.type === 'send' && count?.sent) {
        words.splice(1, 0, `${Math.round((count.opened / count.sent) * 100)}%\u00a0opened`);
    }

    return words.join(' · ');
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
        once: 'once per person',
        again: 'every time it starts',
        after_days: `again after ${plural(entry.days ?? 0, 'day')}`,
    }[entry.rule];
}
