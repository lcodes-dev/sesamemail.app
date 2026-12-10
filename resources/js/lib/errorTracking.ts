import * as Sentry from '@sentry/browser';

export function startErrorTracking(dsn: string): void {
    Sentry.init({ dsn, environment: 'production' });
}
