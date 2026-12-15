import { ButtonLink } from '@/components/ui/Button';
import LogTerminal, { type LogLine } from '@/components/ui/LogTerminal';
import Notice from '@/components/ui/Notice';
import AuthLayout from '@/layouts/AuthLayout';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { AwsConnection, ConnectionRegion } from '@/types';

interface Props {
    connection: AwsConnection;
    regions: Pick<ConnectionRegion, 'region' | 'status' | 'wiring_status' | 'wiring_error'>[];
    steps: LogLine[];
}

const STEPS_PER_REGION = 10;

export default function Show({ connection, regions, steps }: Props) {
    const { base } = useWorkspace();
    const failed = connection.status === 'failed' || regions.some((region) => region.wiring_status === 'failed');
    const done =
        connection.status === 'ready' &&
        regions.length > 0 &&
        regions.every((region) => region.wiring_status === 'ready');
    const running = !failed && !done;

    usePollWhile(running, 1500, ['connection', 'regions', 'steps']);

    const expected = 1 + Math.max(regions.length, 1) * STEPS_PER_REGION;
    const finished = steps.filter((step) => step.status !== 'running').length;
    const progress = done ? 100 : Math.min(95, (finished / expected) * 100);
    const errors = [
        connection.last_error,
        ...regions.map((region) => region.wiring_error && `${region.region}: ${region.wiring_error}`),
    ].filter(Boolean);

    return (
        <AuthLayout
            title="Setting up SES"
            lead="Checking access, then wiring event delivery in each region Sesame found in your account."
            note="Self-hosted setup"
            wide
        >
            <LogTerminal
                lines={running ? [...steps, { id: 'working', label: 'working…', status: 'running' }] : steps}
            />
            <div className="h-1 overflow-hidden rounded bg-fill">
                <div
                    className={`h-full transition-[width] duration-400 ${failed ? 'bg-bad' : 'bg-primary'}`}
                    style={{ width: `${progress}%` }}
                />
            </div>

            {failed && (
                <Notice tone="bad">
                    {errors.map((error) => (
                        <p key={error} className="m-0">
                            {error}
                        </p>
                    ))}
                </Notice>
            )}

            <div className="mt-1 flex items-center justify-between gap-2">
                <ButtonLink href={`${base}/aws-connections/create`} variant="secondary">
                    ← Back
                </ButtonLink>
                {done ? (
                    <ButtonLink href={`${base}/overview`}>Continue to Overview</ButtonLink>
                ) : (
                    <ButtonLink href={`${base}/overview`} variant="secondary">
                        {failed ? 'Skip for now' : 'Continue in the background'}
                    </ButtonLink>
                )}
            </div>
        </AuthLayout>
    );
}
