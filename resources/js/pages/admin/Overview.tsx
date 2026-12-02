import Card from '@/components/Card';
import AdminLayout from '@/layouts/AdminLayout';

interface Props {
    workspaces: number;
    users: number;
}

export default function Overview({ workspaces, users }: Props) {
    return (
        <AdminLayout title="Overview">
            <div className="mb-[22px]">
                <h1 className="m-0">Platform</h1>
                <p className="mt-1 text-ink-muted">Every workspace and account on this install.</p>
            </div>

            <div className="grid grid-cols-2 gap-4">
                <Card title="Workspaces">
                    <div className="text-[26px] font-semibold tracking-[-0.02em]">{workspaces}</div>
                </Card>
                <Card title="Users">
                    <div className="text-[26px] font-semibold tracking-[-0.02em]">{users}</div>
                </Card>
            </div>
        </AdminLayout>
    );
}
