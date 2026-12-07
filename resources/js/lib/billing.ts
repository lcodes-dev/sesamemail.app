import type { Tone } from '@/components/Pill';
import type { SubscriptionStatus } from '@/types';

export const plans = { own_aws: 'Own AWS', managed: 'Managed' };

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
