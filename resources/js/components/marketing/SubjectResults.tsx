import { router } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Pill from '@/components/ui/Pill';
import { dateTime, number } from '@/lib/format';
import type { Campaign, VariantResult } from '@/types';

const share = (part: number, whole: number) => (whole > 0 ? `${((part / whole) * 100).toFixed(1)}%` : '–');

export default function SubjectResults({
    campaign,
    variants,
    path,
}: {
    campaign: Campaign;
    variants: VariantResult[];
    path: string;
}) {
    const testing =
        ['sending', 'paused'].includes(campaign.status) && campaign.test_ends_at && !campaign.winner_variant_id;

    return (
        <Card
            title="Subject lines"
            description={testing ? `The winner goes to everyone else ${dateTime(campaign.test_ends_at!)}.` : undefined}
            flush
        >
            <table className="data-table">
                <thead>
                    <tr>
                        <th>Subject</th>
                        <th className="text-right">Sent</th>
                        <th className="text-right">Opened</th>
                        <th className="text-right">Clicked</th>
                        {testing && <th />}
                    </tr>
                </thead>
                <tbody>
                    {variants.map((variant) => (
                        <tr key={variant.id}>
                            <td>
                                {variant.subject}{' '}
                                {variant.id === campaign.winner_variant_id && <Pill tone="ok">Winner</Pill>}
                            </td>
                            <td className="text-right tabular-nums">{number(variant.sent)}</td>
                            <td className="text-right tabular-nums">{share(variant.opened, variant.sent)}</td>
                            <td className="text-right tabular-nums">{share(variant.clicked, variant.sent)}</td>
                            {testing && (
                                <td className="text-right">
                                    <Button
                                        variant="secondary"
                                        onClick={() =>
                                            router.post(
                                                `${path}/winners`,
                                                { variant_id: variant.id },
                                                { preserveScroll: true },
                                            )
                                        }
                                    >
                                        Send this one
                                    </Button>
                                </td>
                            )}
                        </tr>
                    ))}
                </tbody>
            </table>
        </Card>
    );
}
