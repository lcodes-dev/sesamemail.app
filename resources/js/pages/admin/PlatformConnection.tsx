import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import { Question } from '@/components/Choice';
import Drawer from '@/components/Drawer';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import AdminLayout from '@/layouts/AdminLayout';
import { dateTime } from '@/lib/format';

interface Connection {
    id: string;
    workspace: string | null;
    account_id: string | null;
    serves_tenants: boolean;
    regions: string[];
    accepted: { by: string; at: string; version: string } | null;
}

interface Props {
    connections: Connection[];
    statement: string[];
    statement_version: string;
    can_operate: boolean;
}

export default function PlatformConnection({ connections, statement, statement_version, can_operate }: Props) {
    const [accepting, setAccepting] = useState<Connection | null>(null);
    const serving = connections.some((connection) => connection.serves_tenants);

    return (
        <AdminLayout title="Shared AWS">
            <PageHeader
                title="Shared AWS"
                description="The AWS account tenant workspaces send through. Each tenant gets its own SES tenant in it."
            />

            <Card flush>
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Account</th>
                            <th className="max-md:hidden">Regions</th>
                            <th>Tenants</th>
                            <th />
                        </tr>
                    </thead>
                    <tbody>
                        {connections.map((connection) => (
                            <tr key={connection.id}>
                                <td>
                                    <b className="font-semibold">{connection.workspace ?? 'Platform'}</b>
                                    <div className="font-mono text-xs text-ink-muted">{connection.account_id}</div>
                                </td>
                                <td className="font-mono text-[12.5px] max-md:hidden">
                                    {connection.regions.join(', ')}
                                </td>
                                <td>
                                    {connection.serves_tenants ? (
                                        <>
                                            <Pill status="active">Serving tenants</Pill>
                                            {connection.accepted && (
                                                <div className="mt-1 text-xs text-ink-muted">
                                                    Accepted by {connection.accepted.by},{' '}
                                                    {dateTime(connection.accepted.at)}
                                                </div>
                                            )}
                                        </>
                                    ) : (
                                        <span className="text-ink-muted">Off</span>
                                    )}
                                </td>
                                <td className="text-right">
                                    {can_operate && !serving && (
                                        <Button variant="secondary" onClick={() => setAccepting(connection)}>
                                            Serve tenants
                                        </Button>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {connections.length === 0 && (
                    <p className="m-0 px-3.5 py-4 text-ink-muted">Connect an AWS account to a workspace first.</p>
                )}
            </Card>

            {accepting && (
                <Accept
                    connection={accepting}
                    statement={statement}
                    version={statement_version}
                    onClose={() => setAccepting(null)}
                />
            )}
        </AdminLayout>
    );
}

interface AcceptProps {
    connection: Connection;
    statement: string[];
    version: string;
    onClose: () => void;
}

function Accept({ connection, statement, version, onClose }: AcceptProps) {
    const form = useForm({ aws_connection_id: connection.id, accepted: false });
    const submit = () => form.post('/admin/operator-acceptances', { onSuccess: onClose });

    return (
        <Drawer
            title="Serve tenants from this account"
            onClose={onClose}
            footer={
                <>
                    <Button variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button onClick={submit} disabled={form.processing || !form.data.accepted}>
                        Serve tenants
                    </Button>
                </>
            }
        >
            <Question
                title="What you take on as the operator"
                lead={`AWS account ${connection.account_id ?? ''}. Statement version ${version}.`}
            />
            <ul className="m-0 flex flex-col gap-2 pl-4.5 text-[13px]">
                {statement.map((line) => (
                    <li key={line}>{line}</li>
                ))}
            </ul>
            <label className="flex items-start gap-2 text-[13px]">
                <input
                    type="checkbox"
                    className="mt-0.5"
                    checked={form.data.accepted}
                    onChange={(event) => form.setData('accepted', event.target.checked)}
                />
                <span>
                    I accept these responsibilities for every tenant on this account.
                    {(form.errors.accepted || form.errors.aws_connection_id) && (
                        <span className="block text-xs text-bad">
                            {form.errors.accepted ?? form.errors.aws_connection_id}
                        </span>
                    )}
                </span>
            </label>
        </Drawer>
    );
}
