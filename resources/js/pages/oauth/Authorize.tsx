import { useForm } from '@inertiajs/react';

import Button from '@/components/Button';
import { Choice } from '@/components/Choice';
import AuthLayout from '@/layouts/AuthLayout';

interface Request {
    client_id: string;
    redirect_uri: string;
    code_challenge: string;
    state: string | null;
}

interface Props {
    error?: string;
    app?: string;
    app_host?: string;
    workspaces?: { slug: string; name: string }[];
    request?: Request;
}

export default function Authorize({ error, app, app_host, workspaces = [], request }: Props) {
    if (error || !request) {
        return (
            <AuthLayout title="Can’t connect this app" lead={error}>
                <p className="m-0 text-ink-muted">Start again from the app, or ask its developer for help.</p>
            </AuthLayout>
        );
    }
    if (workspaces.length === 0) {
        return (
            <AuthLayout title={`Connect ${app}`} lead="Your role doesn’t let you edit templates in any workspace.">
                <p className="m-0 text-ink-muted">Ask an owner or admin to make you a developer or campaign manager.</p>
            </AuthLayout>
        );
    }

    return <Consent app={app ?? 'This app'} appHost={app_host ?? ''} workspaces={workspaces} request={request} />;
}

function Consent({
    app,
    appHost,
    workspaces,
    request,
}: {
    app: string;
    appHost: string;
    workspaces: { slug: string; name: string }[];
    request: Request;
}) {
    const form = useForm({ ...request, workspace: workspaces[0].slug, allow: true });
    const chosen = workspaces.find((workspace) => workspace.slug === form.data.workspace)?.name;
    const decide = (allow: boolean) => {
        form.transform((data) => ({ ...data, allow }));
        form.post('/oauth/authorize');
    };

    return (
        <AuthLayout title={`Allow ${app} to edit ${chosen}’s templates?`} lead={`You’ll go back to ${appHost}.`}>
            {workspaces.length > 1 && (
                <div className="grid gap-2">
                    {workspaces.map((workspace) => (
                        <Choice
                            key={workspace.slug}
                            selected={form.data.workspace === workspace.slug}
                            onSelect={() => form.setData('workspace', workspace.slug)}
                            title={workspace.name}
                            detail="Only this workspace"
                        />
                    ))}
                </div>
            )}
            <div className="grid gap-1 text-[13.5px]">
                <p className="m-0 font-semibold">It can</p>
                <p className="m-0 text-ink-muted">Read and write templates and their images, and preview them.</p>
                <p className="mt-2 mb-0 font-semibold">It can’t</p>
                <p className="m-0 text-ink-muted">Approve a version, send email or see your contacts.</p>
            </div>
            <div className="flex gap-2">
                <Button variant="secondary" className="flex-1" disabled={form.processing} onClick={() => decide(false)}>
                    Cancel
                </Button>
                <Button className="flex-1" disabled={form.processing} onClick={() => decide(true)}>
                    Allow
                </Button>
            </div>
        </AuthLayout>
    );
}
