import { Head } from '@inertiajs/react';

import { Logo } from '@/components/ui/primitives';

export default function PublicLayout({ title, children }: { title: string; children: React.ReactNode }) {
    return (
        <>
            <Head title={title} />
            <div className="flex min-h-screen flex-col items-center px-5 py-10">
                <div className="mb-8">
                    <Logo />
                </div>
                <main className="w-full max-w-[520px]">{children}</main>
            </div>
        </>
    );
}
