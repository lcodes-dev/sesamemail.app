import { ButtonLink } from '@/components/ui/Button';
import Notice from '@/components/ui/Notice';
import { useWorkspace } from '@/lib/hooks';

/** Why a list or template can't be deleted yet, with the way to the campaigns that use it. */
export default function KeptByCampaigns({ children }: { children: string }) {
    const { base } = useWorkspace();

    return (
        <Notice
            tone="bad"
            action={
                <ButtonLink href={`${base}/campaigns`} variant="secondary" size="sm">
                    See campaigns
                </ButtonLink>
            }
        >
            {children}
        </Notice>
    );
}
