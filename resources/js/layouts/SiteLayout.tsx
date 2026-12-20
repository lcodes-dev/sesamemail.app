import '../../css/site.css';

import { useEffect } from 'react';

import Newsletter from '@/components/site/Newsletter';
import SiteFooter from '@/components/site/SiteFooter';
import SiteHeader from '@/components/site/SiteHeader';

/** The public site's frame. Its pages are designed in light only, so the app's dark mode waits until you leave. */
export default function SiteLayout({
    page,
    newsletter = true,
    children,
}: {
    page: string;
    newsletter?: boolean;
    children: React.ReactNode;
}) {
    useEffect(() => {
        const root = document.documentElement;
        const mode = root.dataset.mode;
        root.dataset.mode = 'light';

        return () => {
            if (mode) {
                root.dataset.mode = mode;
            } else {
                delete root.dataset.mode;
            }
        };
    }, []);

    return (
        <div className={`site pg-${page}`}>
            <SiteHeader />
            <main>{children}</main>
            {newsletter && <Newsletter />}
            <SiteFooter />
        </div>
    );
}
