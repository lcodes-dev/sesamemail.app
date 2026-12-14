import { InfiniteScroll } from '@inertiajs/react';

import Button from '@/components/ui/Button';

export default function LoadMore({
    data,
    size = 'md',
    bordered = true,
    children,
}: {
    data: string;
    size?: 'md' | 'sm';
    bordered?: boolean;
    children: React.ReactNode;
}) {
    return (
        <InfiniteScroll
            data={data}
            manual
            next={({ loading, fetch, hasMore }) =>
                hasMore && (
                    <div className={`${bordered ? 'border-t border-line ' : ''}p-3 text-center`}>
                        <Button variant="secondary" size={size} onClick={fetch} disabled={loading}>
                            {loading ? 'Loading…' : 'Load more'}
                        </Button>
                    </div>
                )
            }
        >
            {children}
        </InfiniteScroll>
    );
}
