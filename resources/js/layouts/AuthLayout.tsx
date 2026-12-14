import { Head } from '@inertiajs/react';

import { Logo } from '@/components/ui/primitives';
import { ToastProvider } from '@/components/ui/Toast';

interface Props {
    title: string;
    lead?: React.ReactNode;
    note?: React.ReactNode;
    wide?: boolean;
    footer?: React.ReactNode;
    children: React.ReactNode;
}

export default function AuthLayout({ title, lead, note, wide = false, footer, children }: Props) {
    return (
        <ToastProvider>
            <Head title={title} />
            <div className="flex min-h-screen flex-col">
                <div className="flex h-[60px] items-center justify-between px-7">
                    <Logo />
                    {note && <div className="text-ui text-ink-muted">{note}</div>}
                </div>
                <div className="flex flex-1 justify-center px-5 pt-6 pb-[60px]">
                    <div className={`w-full ${wide ? 'max-w-[640px]' : 'max-w-[420px]'}`}>
                        <div className="rounded-[18px] border border-line bg-surface shadow-card">
                            <div className="px-7 pt-7 pb-2">
                                <h1 className="m-0">{title}</h1>
                                {lead && <p className="mt-1.5 text-ink-soft">{lead}</p>}
                            </div>
                            <div className="flex flex-col gap-4 px-7 pt-5 pb-6">{children}</div>
                        </div>
                        {footer && <div className="mt-4 text-center text-ui text-ink-soft">{footer}</div>}
                    </div>
                </div>
            </div>
        </ToastProvider>
    );
}
