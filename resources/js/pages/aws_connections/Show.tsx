import { ButtonLink } from '@/components/Button';
import LogTerminal, { type LogLine } from '@/components/LogTerminal';
import Stepper from '@/components/Stepper';
import AuthLayout from '@/layouts/AuthLayout';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { AwsConnection, ConnectionRegion } from '@/types';

interface Props {
    connection: AwsConnection;
    regions: (Pick<ConnectionRegion, 'region' | 'status' | 'wiring_status' | 'wiring_error'> & {
        provision_status: 'provisioning' | 'active' | 'review' | 'failed' | null;
        provision_error: string | null;
    })[];
    steps: LogLine[];
}

const STEPS_PER_REGION = 10;

export default function Show({ connection, regions, steps }: Props) {
    const { base } = useWorkspace();
    const failed =
        connection.status === 'failed' ||
        regions.some((region) => region.wiring_status === 'failed' || region.provision_status === 'failed');
    const done =
        connection.status === 'ready' &&
        regions.length > 0 &&
        regions.every((region) => region.wiring_status === 'ready' && region.provision_status === 'active');
    const running = !failed && !done;

    usePollWhile(running, 1500, ['connection', 'regions', 'steps']);

    const expected = 1 + Math.max(regions.length, 1) * STEPS_PER_REGION;
    const finished = steps.filter((step) => step.status !== 'running').length;
    const progress = done ? 100 : Math.min(95, (finished / expected) * 100);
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
                    className={`h-full transition-[width] duration-400 ${failed ? 'bg-bad' : 'bg-primary'}`}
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
