import type { Tone } from '@/components/ui/Pill';
import type { BillingInterval, Plan, SubscriptionStatus } from '@/types';

export const TRIAL_DAYS = 7;

export const planNames: Record<Plan, string> = {
    send: 'Send',
    send_inbox: 'Send + Inbox',
    send_marketing: 'Send + Marketing',
    engage: 'Engage',
};

const monthly: Record<Plan, number> = { send: 5, send_inbox: 15, send_marketing: 25, engage: 30 };

export const addOns = {
    inbox: { name: 'Inbox', price: 10, description: 'Shared inbox for support@ and hello@' },
    marketing: { name: 'Marketing', price: 20, description: 'Audience and campaigns' },
};

export type AddOn = keyof typeof addOns;

export const addOnOf = { marketing: 'marketing', mailboxes: 'inbox' } as const;

export function price(plan: Plan, interval: BillingInterval) {
    return interval === 'yearly' ? monthly[plan] * 10 : monthly[plan];
}

export function addOnPrice(key: AddOn, interval: BillingInterval) {
    return interval === 'yearly' ? addOns[key].price * 10 : addOns[key].price;
}

export function upgradeDelta(current: Plan, next: Plan, interval: BillingInterval) {
    return price(next, interval) - price(current, interval);
}

export function engageSavings(interval: BillingInterval) {
    const separately = price('send', interval) + addOnPrice('inbox', interval) + addOnPrice('marketing', interval);
    return separately - price('engage', interval);
}

export const per = (interval: BillingInterval) => (interval === 'yearly' ? '/year' : '/month');

export function planWith(inbox: boolean, marketing: boolean): Plan {
    if (inbox && marketing) {
        return 'engage';
    }
    return inbox ? 'send_inbox' : marketing ? 'send_marketing' : 'send';
}

export const includes = (plan: Plan) => ({
    inbox: plan === 'send_inbox' || plan === 'engage',
    marketing: plan === 'send_marketing' || plan === 'engage',
});

export const isLate = (status?: SubscriptionStatus | null) => status === 'past_due' || status === 'unpaid';

export const isEnding = (status?: SubscriptionStatus | null) => status === 'scheduled_cancel' || status === 'canceled';

export function daysLeftLabel(daysLeft: number, capitalize = false) {
    if (daysLeft === 0) {
        return capitalize ? 'Ends today' : 'ends today';
    }
    return `${daysLeft} day${daysLeft === 1 ? '' : 's'} left`;
}

export const subscriptionPills: Record<SubscriptionStatus, { tone: Tone; label: string }> = {
    active: { tone: 'ok', label: 'Active' },
    trialing: { tone: 'ok', label: 'Trial' },
    past_due: { tone: 'warn', label: 'Payment failed' },
    unpaid: { tone: 'bad', label: 'Unpaid' },
    paused: { tone: 'warn', label: 'Paused' },
    scheduled_cancel: { tone: 'warn', label: 'Cancels at period end' },
    canceled: { tone: 'neutral', label: 'Canceled' },
    expired: { tone: 'neutral', label: 'Expired' },
    disputed: { tone: 'bad', label: 'Disputed' },
};

export const sendIncludes = [
    'Addresses and domains',
    'Regions',
    'Sending API',
    'Templates with AI editing',
    'Events',
    'MCP',
];

const weekdayFormat = new Intl.DateTimeFormat('en', { weekday: 'long' });

export const weekday = (value: string) => weekdayFormat.format(new Date(value));
