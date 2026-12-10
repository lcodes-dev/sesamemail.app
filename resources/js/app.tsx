import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
void createInertiaApp({
    serverHead: true,
    progress: {
        color: '#dc9a12',
    },
});

// The root view only sets this in production, so the SDK never loads anywhere else.
const sentryDsn =
    typeof document !== 'undefined'
        ? document.querySelector<HTMLMetaElement>('meta[name="sentry-dsn"]')?.content
        : undefined;
if (sentryDsn) {
    void import('./lib/errorTracking').then(({ startErrorTracking }) => startErrorTracking(sentryDsn));
}

if (import.meta.env.DEV && typeof document !== 'undefined') {
    document.addEventListener('laravel:restarted', (event) => {
        event.preventDefault();
        router.reload();
    });
}
