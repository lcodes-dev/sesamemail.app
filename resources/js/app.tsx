import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
void createInertiaApp({
    serverHead: true,
    progress: {
        color: '#dc9a12',
    },
});

if (import.meta.env.DEV && typeof document !== 'undefined') {
    document.addEventListener('laravel:restarted', (event) => {
        event.preventDefault();
        router.reload();
    });
}
