import Card from '@/components/ui/Card';
import { Logo } from '@/components/ui/primitives';
import Notice from '@/components/ui/Notice';

interface Schema {
    $ref?: string;
    type?: string | string[];
    description?: string;
    enum?: string[];
    required?: string[];
    properties?: Record<string, Schema>;
    items?: Schema;
}

interface Operation {
    summary: string;
    description?: string;
    parameters?: { name: string; in: string; required?: boolean; description?: string; schema: Schema }[];
    requestBody?: { content: Record<string, { schema: Schema; example?: unknown }> };
    responses: Record<string, { description?: string; $ref?: string }>;
}

interface Spec {
    info: { title: string; description: string };
    servers: { url: string }[];
    paths: Record<string, Record<string, Operation>>;
    components: { schemas: Record<string, Schema>; responses: Record<string, { description: string }> };
}

export default function ApiDocs({ spec, root }: { spec: Spec; root: string }) {
    const resolve = (schema: Schema): Schema =>
        schema.$ref ? resolve(spec.components.schemas[schema.$ref.split('/').pop() ?? ''] ?? {}) : schema;
    const errorCodes = resolve({ $ref: '#/components/schemas/Error' }).properties?.error.properties?.code.enum ?? [];

    return (
        <>
            <div className="mx-auto flex max-w-[860px] flex-col gap-3 px-5 py-8">
                <Logo />
                <div className="mt-4">
                    <h1 className="m-0">{spec.info.title}</h1>
                    <p className="mt-1 text-ink-muted">{spec.info.description}</p>
                    <p className="mt-1 text-ui text-ink-muted">
                        Base path <code className="font-mono">{spec.servers[0]?.url}</code> · header{' '}
                        <code className="font-mono">Authorization: Bearer ssm_live_…</code> · OpenAPI at{' '}
                        <a href="/v1/openapi.json">/v1/openapi.json</a>
                    </p>
                </div>

                {Object.entries(spec.paths).flatMap(([path, methods]) =>
                    Object.entries(methods).map(([method, operation]) => (
                        <section
                            key={`${method} ${path}`}
                            id={`${method}${path.replace(/[/{}]+/g, '-').replace(/-$/, '')}`}
                        >
                            <Card
                                title={
                                    <>
                                        <span className="rounded-md bg-honey px-1.5 font-mono text-xs text-bubble-ink uppercase">
                                            {method}
                                        </span>
                                        <code className="font-mono text-ui">{path}</code>
                                    </>
                                }
                                description={operation.summary}
                            >
                                <div className="flex flex-col gap-3 text-ui">
                                    {operation.description && <p className="m-0">{operation.description}</p>}
                                    {operation.parameters && (
                                        <Fields
                                            rows={operation.parameters.map((parameter) => ({
                                                name: parameter.name,
                                                type: `${parameter.in} · ${typeOf(parameter.schema)}`,
                                                description: parameter.description,
                                                required: parameter.required,
                                            }))}
                                        />
                                    )}
                                    {Object.values(operation.requestBody?.content ?? {}).map(({ schema, example }) => {
                                        const body = resolve(schema);

                                        return (
                                            <div key="body" className="flex flex-col gap-3">
                                                <Fields
                                                    rows={Object.entries(body.properties ?? {}).map(
                                                        ([name, property]) => ({
                                                            name,
                                                            type: typeOf(property),
                                                            description: property.description,
                                                            required: body.required?.includes(name),
                                                        }),
                                                    )}
                                                />
                                                {example !== undefined && (
                                                    <Code>{JSON.stringify(example, null, 2)}</Code>
                                                )}
                                            </div>
                                        );
                                    })}
                                    <ul className="m-0 flex list-none flex-col gap-1 p-0 text-ui">
                                        {Object.entries(operation.responses).map(([status, response]) => (
                                            <li key={status}>
                                                <code className="font-mono font-semibold">{status}</code>{' '}
                                                <span className="text-ink-muted">
                                                    {response.description ??
                                                        spec.components.responses[response.$ref?.split('/').pop() ?? '']
                                                            ?.description}
                                                </span>
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                            </Card>
                        </section>
                    )),
                )}

                <Card title="Errors">
                    <p className="m-0 text-ui">
                        Refusals come back as{' '}
                        <code className="font-mono">{'{"error": {"code", "message", "details"}}'}</code>. The code names
                        the check that refused the request:{' '}
                        {errorCodes.map((code, index) => (
                            <span key={code}>
                                {index > 0 && ', '}
                                <code className="font-mono">{code}</code>
                            </span>
                        ))}
                        . A missing, wrong or revoked key gets a <code className="font-mono">401</code> with{' '}
                        <code className="font-mono">{'{"message": "Unauthenticated."}'}</code> instead.
                    </p>
                </Card>

                <section id="webhooks">
                    <Card title="Checking a webhook">
                        <div className="flex flex-col gap-3 text-ui">
                            <p className="m-0">
                                Sesame signs every request the{' '}
                                <a href="https://www.standardwebhooks.com" target="_blank" rel="noopener noreferrer">
                                    Standard Webhooks
                                </a>{' '}
                                way, so its libraries can check one for you:
                            </p>
                            <Code>
                                {`import { Webhook } from "standardwebhooks";

const event = new Webhook(process.env.SESAME_WEBHOOK_SECRET).verify(rawBody, request.headers);
// { type: "email.bounced", timestamp: "…", data: { message_id, recipient, … } }`}
                            </Code>
                            <p className="m-0">
                                Answer with any 2xx status within 10 seconds. Otherwise Sesame tries 7 more times over
                                about 28 hours, and turns the endpoint off after 5 days of failures or a{' '}
                                <code className="font-mono">410</code>. The same event can arrive twice: its{' '}
                                <code className="font-mono">webhook-id</code> stays the same.
                            </p>
                        </div>
                    </Card>
                </section>

                <section id="direct-sending">
                    <Card title="Sending directly through SES">
                        <div className="flex flex-col gap-3 text-ui">
                            <p className="m-0">
                                With your own AWS account, apps can also send straight through SES and Sesame still
                                tracks those emails. Create send-only SES credentials right on the Developers page
                                (Other ways to send): each key is a scoped IAM user that works with the AWS SDK (such as
                                Laravel Go’s <code className="font-mono">MAIL_MAILER=ses</code>) and with SMTP on port{' '}
                                <b>587</b> (STARTTLS) or <b>465</b> (TLS). Name your workspace’s configuration set,
                                shown on the Developers page, in every email so its events reach Sesame:
                            </p>
                            <Code>X-SES-CONFIGURATION-SET: sesame-acme</Code>
                            <p className="m-0">With an AWS SDK, pass it as the configuration set name:</p>
                            <Code>
                                {`await ses.send(new SendEmailCommand({
  FromEmailAddress: "hello@yourdomain.com",
  Destination: { ToAddresses: ["you@example.com"] },
  Content: { Simple: { Subject: { Data: "Hi" }, Body: { Text: { Data: "Hello" } } } },
  ConfigurationSetName: "sesame-acme",
}));`}
                            </Code>
                            <Notice tone="warn" className="font-semibold text-warn">
                                Sesame’s suppression list can’t stop direct sends, so check it before you send. SES
                                still blocks addresses on your account’s own suppression list.
                            </Notice>
                        </div>
                    </Card>
                </section>

                <section id="mailgun">
                    <Card title="Moving from Mailgun">
                        <div className="flex flex-col gap-3 text-ui">
                            <p className="m-0">
                                Apps that send through Mailgun can send through Sesame instead. Change the address and
                                the key, and keep your code.
                            </p>
                            <table className="data-table rounded-control border border-line">
                                <tbody>
                                    <tr>
                                        <td className="w-[30%] font-semibold">Address</td>
                                        <td className="font-mono text-xs">{root}/v3</td>
                                    </tr>
                                    <tr>
                                        <td className="font-semibold">API key</td>
                                        <td>Any Sesame API key that can send</td>
                                    </tr>
                                    <tr>
                                        <td className="font-semibold">Domain</td>
                                        <td>A sending domain verified in Sesame</td>
                                    </tr>
                                </tbody>
                            </table>
                            <p className="m-0">
                                Before you switch, export your bounces, complaints and unsubscribes from Mailgun and
                                import them under Audience, Suppressed.
                            </p>
                            <p className="m-0">
                                For a <b>self-hosted Ghost</b>, add this to <code>config.production.json</code> and
                                restart Ghost:
                            </p>
                            <Code>
                                {`"bulkEmail": {
  "mailgun": {
    "baseUrl": "${root}/v3",
    "apiKey": "YOUR_SESAME_API_KEY",
    "domain": "news.yourdomain.com"
  }
}`}
                            </Code>
                            <p className="m-0">
                                Ghost then ignores the Mailgun settings in its admin. Send yourself a newsletter to
                                check: it shows up in Sesame under Campaigns. Login emails use Ghost’s separate{' '}
                                <code>mail</code> settings.
                            </p>
                            <p className="m-0">
                                Some libraries add <code>/v3</code> themselves. If you get a 404, leave it out of the
                                address.
                            </p>
                            <p className="m-0">
                                Single emails go out right away. Batches, which carry <code>recipient-variables</code>{' '}
                                and go to up to 1,000 people, become campaigns, so warm-up applies and they need the
                                Marketing add-on. Reading events and taking addresses off the bounce, complaint and
                                unsubscribe lists work too. Mailgun’s templates, mailing lists, routes and webhooks
                                don’t: use Sesame’s own.
                            </p>
                        </div>
                    </Card>
                </section>
            </div>
        </>
    );
}

function Code({ children }: { children: string }) {
    return (
        <pre className="m-0 overflow-x-auto rounded-control bg-panel px-3 py-2.5 font-mono text-xs leading-relaxed text-panel-ink">
            {children}
        </pre>
    );
}

function Fields({ rows }: { rows: { name: string; type: string; description?: string; required?: boolean }[] }) {
    return (
        <table className="data-table rounded-control border border-line">
            <tbody>
                {rows.map((row) => (
                    <tr key={row.name}>
                        <td className="w-[30%] align-top">
                            <code className="font-mono text-ui font-semibold">{row.name}</code>
                            {row.required && <span className="ml-1.5 text-[11px] text-warn">required</span>}
                            <div className="font-mono text-xs text-ink-muted">{row.type}</div>
                        </td>
                        <td className="align-top text-ui text-ink-soft">{row.description}</td>
                    </tr>
                ))}
            </tbody>
        </table>
    );
}

function typeOf(schema: Schema): string {
    if (schema.items) {
        return `${typeOf(schema.items)}[]`;
    }
    if (schema.enum) {
        return schema.enum.join(' | ');
    }

    return [schema.type ?? 'object'].flat().join(' | ');
}
