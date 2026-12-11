export type Delivery = 'forward' | 'direct' | 'subdomain';

/** How email reaches an inbox: forwarded from a mailbox, the whole domain pointed at Sesame, or an `in.` address. */
export default function DeliveryChoice({
    local,
    domain,
    value,
    onChange,
}: {
    local: string;
    domain: string;
    value: Delivery;
    onChange: (delivery: Delivery) => void;
}) {
    const choices: { delivery: Delivery; title: string; detail: React.ReactNode }[] = [
        {
            delivery: 'forward',
            title: `I already get email at ${domain}`,
            detail: 'Forward this address from your current email to Sesame. Your emails stay where they are.',
        },
        {
            delivery: 'direct',
            title: `Nobody gets email at ${domain} yet`,
            detail: (
                <>
                    Point {domain} straight at Sesame. <b className="text-ink">Every</b> email to any address @{domain}{' '}
                    then comes to Sesame, so don’t pick this if anyone has a mailbox there. You can switch later.
                </>
            ),
        },
        {
            delivery: 'subdomain',
            title: 'Use a Sesame address',
            detail: (
                <>
                    People write to <code className="font-mono">{`${local}@in.${domain}`}</code>. Nothing else on{' '}
                    {domain} changes.
                </>
            ),
        },
    ];

    return (
        <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="mb-1.5 text-[13px] font-semibold">How does email reach this inbox?</legend>
            {choices.map((choice) => (
                <label
                    key={choice.delivery}
                    className={`flex cursor-pointer gap-2.5 rounded-[10px] border bg-surface px-3 py-2.5 ${value === choice.delivery ? 'border-ink' : 'border-line'}`}
                >
                    <input
                        type="radio"
                        name="delivery"
                        checked={value === choice.delivery}
                        onChange={() => onChange(choice.delivery)}
                        className="mt-0.5 accent-ink"
                    />
                    <span>
                        <b className="block text-[13.5px]">{choice.title}</b>
                        <small className="block text-xs text-ink-muted">{choice.detail}</small>
                    </span>
                </label>
            ))}
        </fieldset>
    );
}
