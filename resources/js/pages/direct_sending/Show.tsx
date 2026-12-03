import Card from '@/components/Card';
import CopyField from '@/components/CopyField';
import PageHeader from '@/components/PageHeader';
import AppLayout from '@/layouts/AppLayout';

interface Props {
    regions: { region: string; smtp_host: string; configuration_set: string | null }[];
}

export default function Show({ regions }: Props) {
    const example = regions[0];

    return (
        <AppLayout title="Send directly">
            <PageHeader
                title="Send directly"
                description="Your apps can also send straight through SES with your own SMTP credentials or AWS SDK. Sesame still tracks those emails."
            />

            <div className="flex flex-col gap-3">
                <Card title="SMTP and configuration sets" flush>
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>Region</th>
                                <th>SMTP host</th>
                                <th>Configuration set</th>
                            </tr>
                        </thead>
                        <tbody>
                            {regions.map((region) => (
                                <tr key={region.region}>
                                    <td>
                                        <code className="font-mono text-[12.5px]">{region.region}</code>
                                    </td>
                                    <td>
                                        <CopyField value={region.smtp_host} />
                                    </td>
                                    <td>
                                        {region.configuration_set && <CopyField value={region.configuration_set} />}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {regions.length === 0 && (
                        <p className="m-0 px-3.5 py-4 text-ink-muted">No region has finished setting up yet.</p>
                    )}
                </Card>

                {example?.configuration_set && (
                    <Card title="How to use it">
                        <div className="flex flex-col gap-3 text-[13.5px]">
                            <p className="m-0">
                                Use port <b>587</b> (STARTTLS) or <b>465</b> (TLS) with SES SMTP credentials from your
                                AWS account. Name the configuration set in every email so its events reach Sesame:
                            </p>
                            <Code>{`X-SES-CONFIGURATION-SET: ${example.configuration_set}`}</Code>
                            <p className="m-0">With an AWS SDK, pass it as the configuration set name:</p>
                            <Code>
                                {`await ses.send(new SendEmailCommand({
  FromEmailAddress: "hello@yourdomain.com",
  Destination: { ToAddresses: ["you@example.com"] },
  Content: { Simple: { Subject: { Data: "Hi" }, Body: { Text: { Data: "Hello" } } } },
  ConfigurationSetName: "${example.configuration_set}",
}));`}
                            </Code>
                            <p className="m-0 rounded-[9px] bg-warn-bg px-2.5 py-2 font-semibold text-warn">
                                Sesame’s suppression list can’t stop direct sends, so check it before you send. SES
                                still blocks addresses on your account’s own suppression list.
                            </p>
                        </div>
                    </Card>
                )}
            </div>
        </AppLayout>
    );
}

function Code({ children }: { children: string }) {
    return (
        <pre className="m-0 overflow-x-auto rounded-[10px] bg-panel px-3 py-2.5 font-mono text-xs leading-relaxed text-panel-ink">
            {children}
        </pre>
    );
}
