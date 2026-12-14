import { useState } from 'react';

import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import PlanPicker from '@/components/billing/PlanPicker';
import ProgressBar from '@/components/ui/ProgressBar';
import { TRIAL_DAYS } from '@/lib/billing';
import { day } from '@/lib/format';
import type { Billing } from '@/types';

export function TrialBox({ billing, canManage }: { billing: Billing; canManage: boolean }) {
    const [choosing, setChoosing] = useState(false);
    const trial = billing.trial!;
    const soon = trial.days_left <= 2;
    const used = TRIAL_DAYS - trial.days_left;
    const edge = soon ? 'border-warn-seed' : 'border-line';

    if (!canManage) {
        return (
            <p className="m-0 rounded-card border border-line bg-surface px-3.5 py-2.5 text-ui text-ink-muted shadow-card">
                Free trial, ends {day(trial.ends_at)}. Ask the workspace owner to choose a plan to keep sending.
            </p>
        );
    }

    return (
        <section
            className={`overflow-hidden rounded-card border shadow-card ${edge} ${soon ? 'bg-warn-bg' : 'bg-surface'}`}
        >
            <header className={`flex flex-wrap items-center gap-x-3 gap-y-1 border-b ${edge} px-3.5 py-2.5`}>
                <h2 className="m-0 text-[14.5px]">
                    {trial.days_left === 0
                        ? 'Trial ends today'
                        : `Free trial · ${trial.days_left} day${trial.days_left === 1 ? '' : 's'} left`}
                </h2>
                <span className="ml-auto text-ui text-ink-muted">Everything unlocked</span>
            </header>
            <div className="px-3.5 pt-3">
                <div className="flex justify-between text-ui text-ink-muted">
                    <span>
                        {used} of {TRIAL_DAYS} days
                    </span>
                    <span>Trial ends {day(trial.ends_at)}</span>
                </div>
                <ProgressBar
                    percent={(used / TRIAL_DAYS) * 100}
                    size="sm"
                    tone={soon ? 'warn' : 'ink'}
                    className="mt-1.5"
                />
            </div>
            <footer className="flex items-center gap-3 px-3.5 py-3">
                <span className="text-ui text-ink-muted">AWS bills your sending directly.</span>
                <Button className="ml-auto" onClick={() => setChoosing(true)}>
                    Choose a plan
                </Button>
            </footer>
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </section>
    );
}

export function TrialEnded({ billing, canManage }: { billing: Billing; canManage: boolean }) {
    const [choosing, setChoosing] = useState(false);

    return (
        <section className="mb-3 flex items-center gap-3 rounded-card border border-bad-seed bg-bad-bg px-3 py-2.5 shadow-card">
            <span className="grid size-[30px] flex-none place-items-center rounded-full bg-surface text-bad">
                <Icon name="pause" className="size-[15px]" />
            </span>
            <div className="min-w-0 flex-1">
                <b className="font-display text-sm text-bad-seed-ink">Your trial ended.</b>{' '}
                <span className="text-ui">Sending is paused until you choose a plan.</span>
                <small className="block text-xs text-ink-muted">
                    {canManage
                        ? 'Nothing is lost: your addresses, templates, contacts and campaigns are kept.'
                        : 'Ask the workspace owner to choose a plan.'}
                </small>
            </div>
            {canManage && (
                <Button onClick={() => setChoosing(true)}>
                    Choose a plan<span className="font-medium opacity-75 max-sm:hidden"> · from $5/month</span>
                </Button>
            )}
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </section>
    );
}
