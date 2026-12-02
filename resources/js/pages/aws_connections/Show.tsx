import { usePoll } from '@inertiajs/react';
import { useEffect } from 'react';

import { ButtonLink } from '@/components/Button';
import LogTerminal, { type LogLine } from '@/components/LogTerminal';
import Stepper from '@/components/Stepper';
import AuthLayout from '@/layouts/AuthLayout';

interface Props {
    workspace_slug: string;
    connection: {
        account_id: string | null;
        status: 'pending' | 'ready' | 'degraded' | 'failed';
        last_error: string | null;
    };
    regions: {
        region: string;
        status: string;
        wiring_status: 'pending' | 'ready' | 'failed';
        wiring_error: string | null;
        provision_status: 'provisioning' | 'active' | 'review' | 'failed' | null;
        provision_error: string | null;
    }[];
    steps: LogLine[];
}

const STEPS_PER_REGION = 10;

export default function Show({ workspace_slug, connection, regions, steps }: Props) {
    const failed =
        connection.status === 'failed' ||
        regions.some((region) => region.wiring_status === 'failed' || region.provision_status === 'failed');
    const done =
        connection.status === 'ready' &&
        regions.length > 0 &&
        regions.every((region) => region.wiring_status === 'ready' && region.provision_status === 'active');
    const running = !failed && !done;

    const { stop } = usePoll(1500, { only: ['connection', 'regions', 'steps'] }, { autoStart: running });
    useEffect(() => {
        if (!running) {
            stop();
        }
    }, [running, stop]);

    const expected = 1 + Math.max(regions.length, 1) * STEPS_PER_REGION;
    const finished = steps.filter((step) => step.status !== 'running').length;
    const progress = done ? 100 : Math.min(95, (finished / expected) * 100);
    const base = `/w/${workspace_slug}`;
    const errors = [
        connection.last_error,
        ...regions.flatMap((region) =>
            [region.wiring_error, region.provision_error].map((error) => error && `${region.region}: ${error}`),
        ),
    ].filter(Boolean);

    return (
        <AuthLayout
            title="Verifying access"
            lead="Checking permissions and reading account status in each region you selected."
            note="Self-hosted setup"
            wide
        >
            <Stepper steps={['Connect AWS', 'Verify access', 'Add a domain', 'Ready']} current={done ? 2 : 1} />

            <LogTerminal
                lines={running ? [...steps, { id: 'working', label: 'working…', status: 'running' }] : steps}
            />
            <div className="h-1 overflow-hidden rounded bg-fill">
                <div
                    className={`h-full transition-[width] duration-400 ${failed ? 'bg-bad' : 'bg-ink'}`}
                    style={{ width: `${progress}%` }}
                />
            </div>

            {failed && (
                <div className="rounded-lg bg-bad-bg px-3.5 py-3 text-[13px] text-bad">
                    {errors.map((error) => (
                        <p key={error}>{error}</p>
                    ))}
                </div>
            )}

            <div className="mt-1 flex items-center justify-between gap-2">
                <ButtonLink href={`${base}/aws-connections/create`} variant="secondary">
                    ← Back
                </ButtonLink>
                {done ? (
                    <ButtonLink href={`${base}/identities`}>Continue</ButtonLink>
                ) : (
                    <ButtonLink href={base} variant="secondary">
                        {failed ? 'Skip for now' : 'Continue in the background'}
                    </ButtonLink>
                )}
            </div>
        </AuthLayout>
    );
}
