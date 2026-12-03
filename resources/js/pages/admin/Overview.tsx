import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import AdminLayout from '@/layouts/AdminLayout';

interface Props {
    workspaces: number;
    users: number;
}

export default function Overview({ workspaces, users }: Props) {
    return (
        <AdminLayout title="Overview">
            <PageHeader title="Platform" description="Every workspace and account on this install." />

            <div className="grid grid-cols-2 gap-3">
                <Card title="Workspaces">
                    <div className="font-display text-[26px] font-extrabold tracking-[-0.03em]">{workspaces}</div>
                </Card>
                <Card title="Users">
                    <div className="font-display text-[26px] font-extrabold tracking-[-0.03em]">{users}</div>
                </Card>
            </div>
        </AdminLayout>
    );
}
