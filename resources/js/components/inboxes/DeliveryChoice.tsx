import RadioCards from '@/components/ui/RadioCards';

export type Delivery = 'forward' | 'direct' | 'subdomain';

/**
 * How email reaches an inbox: forwarded from a mailbox, the whole domain pointed at Sesame, or an `in.` address.
 * A domain imported from AWS is never pointed at Sesame: its MX is left to whoever set it up.
 */
export default function DeliveryChoice({
    local,
    domain,
    imported = false,
    value,
    onChange,
}: {
    local: string;
    domain: string;
    imported?: boolean;
    value: Delivery;
    onChange: (delivery: Delivery) => void;
}) {
    return (
        <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="mb-1.5 text-ui font-semibold">How does email reach this inbox?</legend>
            <RadioCards
                name="delivery"
                value={value}
                onChange={onChange}
                options={[
                    {
                        value: 'forward',
                        title: `I already get email at ${domain}`,
                        description:
                            'Forward this address from your current email to Sesame. Your emails stay where they are.',
                    },
                    ...(imported
                        ? []
                        : [
                              {
                                  value: 'direct' as const,
                                  title: `Nobody gets email at ${domain} yet`,
                                  description: (
                                      <>
                                          Point {domain} straight at Sesame. <b className="text-ink">Every</b> email to
                                          any address @{domain} then comes to Sesame, so don’t pick this if anyone has a
                                          mailbox there. You can switch later.
                                      </>
                                  ),
                              },
                          ]),
                    {
                        value: 'subdomain',
                        title: 'Use a Sesame address',
                        description: (
                            <>
                                People write to <code className="font-mono">{`${local}@in.${domain}`}</code>. Nothing
                                else on {domain} changes.
                            </>
                        ),
                    },
                ]}
            />
        </fieldset>
    );
}
