import PublicLayout from '@/layouts/PublicLayout';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    return (
        <PublicLayout title={`${error.status}`}>
            <div className="flex items-center justify-center gap-4 pt-16 text-ink-muted">
                <span className="border-r border-line pr-4 text-lg font-medium text-ink">{error.status}</span>
                <p className="text-sm">{error.message}</p>
            </div>
        </PublicLayout>
    );
}
