import { Head } from '@inertiajs/react';

import { Logo } from '@/components/ui/primitives';

interface Props {
    title: string;
    /** Full-width bands under the page. */
    footer?: React.ReactNode;
    wide?: boolean;
    /** Keeps the light look in dark mode, for pages made of a customer's emails. */
    light?: boolean;
    children: React.ReactNode;
}

export default function PublicLayout({ title, footer, wide = false, light = false, children }: Props) {
    return (
        <>
            <Head title={title} />
            <div className="flex min-h-screen flex-col" data-always-light={light || undefined}>
                <div className="flex flex-1 flex-col items-center px-5 py-10">
                    <div className="mb-8">
                        <Logo />
                    </div>
                    <main className={`w-full ${wide ? 'max-w-[640px]' : 'max-w-[520px]'}`}>{children}</main>
                </div>
                {footer}
            </div>
        </>
    );
}
