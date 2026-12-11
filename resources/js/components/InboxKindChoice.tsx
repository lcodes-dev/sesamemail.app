import RadioCards from '@/components/RadioCards';
import type { InboxKind } from '@/types';

/** A shared inbox just keeps email open or archived; a support inbox adds the ticket workflow. */
export default function InboxKindChoice({
    value,
    onChange,
}: {
    value: InboxKind;
    onChange: (kind: InboxKind) => void;
}) {
    return (
        <div className="flex flex-col gap-1.5">
            <span className="text-[13px] font-semibold">Type</span>
            <RadioCards
                name="kind"
                value={value}
                onChange={onChange}
                options={[
                    {
                        value: 'shared',
                        title: 'Shared inbox',
                        description:
                            'Email lands here for the team to read and answer, then archive. Good for campaign replies and contact addresses.',
                    },
                    {
                        value: 'support',
                        title: 'Support inbox',
                        description:
                            'Every email becomes a numbered ticket with Open, Waiting and Closed, priority and an assignee, plus automatic replies and a closing email.',
                    },
                ]}
            />
        </div>
    );
}
