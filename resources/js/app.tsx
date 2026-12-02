import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
import type { ComponentType } from 'react';

const pages = import.meta.glob<{ default: ComponentType }>([
    './pages/**/*.tsx',
    '../../crates/saas/resources/js/pages/**/*.tsx',
]);

void createInertiaApp({
    serverHead: true,
    resolve: async (name) => {
        const page = pages[`./pages/${name}.tsx`] ?? pages[`../../crates/saas/resources/js/pages/${name}.tsx`];
        if (!page) {
            throw new Error(`Page not found: ${name}`);
        }
        return (await page()).default;
    },
    progress: {
        color: '#F53003',
    },
});

if (import.meta.env.DEV && typeof document !== 'undefined') {
    document.addEventListener('laravel:restarted', (event) => {
        event.preventDefault();
        router.reload();
    });
}
