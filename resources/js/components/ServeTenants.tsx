import { useForm } from '@inertiajs/react';

import Button from '@/components/Button';
import { Question } from '@/components/Choice';
import Drawer from '@/components/Drawer';

export interface Statement {
    statement: string[];
    statement_version: string;
}

interface Props extends Statement {
    account: { id: string; account_id: string | null };
    onClose: () => void;
}

/** Accepting the operator statement turns an AWS account into the one tenant workspaces send through. */
export default function ServeTenants({ account, statement, statement_version, onClose }: Props) {
    const form = useForm({ aws_connection_id: account.id, accepted: false });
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
                lead={`AWS account ${account.account_id ?? ''}. Statement version ${statement_version}.`}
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
