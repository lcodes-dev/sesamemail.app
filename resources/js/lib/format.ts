import { useLayoutEffect, useState } from 'react';

// The server can't know the reader's time zone, so server rendering and hydration both format in UTC and match.
// useLocalTimeZone then switches the browser to its own zone and re-renders.
let timeZone: string | undefined = 'UTC';
const dateFormats = new Map<string, Intl.DateTimeFormat>();

function dateFormat(locale: string, options: Intl.DateTimeFormatOptions) {
    const key = `${locale} ${timeZone ?? 'local'} ${JSON.stringify(options)}`;
    let format = dateFormats.get(key);
    if (!format) {
        format = new Intl.DateTimeFormat(locale, { ...options, timeZone });
        dateFormats.set(key, format);
    }

    return format;
}

export function useLocalTimeZone() {
    const [, setLocal] = useState(false);

    useLayoutEffect(() => {
        timeZone = undefined;
        setLocal(true);
    }, []);
}

/** "Dec 5 · 21:42". */
export function dateTime(value: string) {
    return `${day(value)} · ${clock(value)}`;
}

const numberFormat = new Intl.NumberFormat('en', { maximumFractionDigits: 0 });

export function number(value: number) {
    return numberFormat.format(value);
}

/** "1 person", "6,000 people". */
export function people(count: number) {
    return plural(count, 'person', 'people');
}

/** "1 day", "3 days". */
export function plural(count: number, one: string, many = `${one}s`) {
    return `${number(count)} ${count === 1 ? one : many}`;
}

const relativeFormat = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });
const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['day', 86_400],
    ['hour', 3_600],
    ['minute', 60],
];

export function ago(value: string) {
    const seconds = (new Date(value).getTime() - Date.now()) / 1000;
    const [unit, size] = units.find(([, size]) => Math.abs(seconds) >= size) ?? ['second', 1];

    return Math.abs(seconds) < 60 ? 'just now' : relativeFormat.format(Math.round(seconds / size), unit);
}

/** Short elapsed time without the trailing "ago" (e.g. "3 hours", "just now"). */
export function since(value: string) {
    return ago(value).replace(' ago', '');
}

export function keyHint(key: { public_id: string; hint: string }) {
    return `ssm_live_${key.public_id.slice(0, 4)}…${key.hint}`;
}

export function meFirst<T extends { id: string }>(items: readonly T[], me: string): T[] {
    return [...items].sort((a, b) => Number(b.id === me) - Number(a.id === me));
}

export function clock(value: string) {
    return dateFormat('en', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(new Date(value));
}

const regionNames: Record<string, string> = {
    'us-east-1': 'N. Virginia',
    'us-east-2': 'Ohio',
    'us-west-1': 'N. California',
    'us-west-2': 'Oregon',
    'ca-central-1': 'Canada (Central)',
    'ca-west-1': 'Calgary',
    'mx-central-1': 'Mexico (Central)',
    'sa-east-1': 'São Paulo',
    'eu-west-1': 'Ireland',
    'eu-west-2': 'London',
    'eu-west-3': 'Paris',
    'eu-central-1': 'Frankfurt',
    'eu-central-2': 'Zurich',
    'eu-north-1': 'Stockholm',
    'eu-south-1': 'Milan',
    'eu-south-2': 'Spain',
    'me-south-1': 'Bahrain',
    'me-central-1': 'UAE',
    'il-central-1': 'Tel Aviv',
    'af-south-1': 'Cape Town',
    'ap-south-1': 'Mumbai',
    'ap-south-2': 'Hyderabad',
    'ap-northeast-1': 'Tokyo',
    'ap-northeast-2': 'Seoul',
    'ap-northeast-3': 'Osaka',
    'ap-southeast-1': 'Singapore',
    'ap-southeast-2': 'Sydney',
    'ap-southeast-3': 'Jakarta',
    'ap-southeast-4': 'Melbourne',
    'ap-southeast-5': 'Malaysia',
    'ap-southeast-6': 'New Zealand',
    'ap-southeast-7': 'Thailand',
    'ap-east-1': 'Hong Kong',
    'ap-east-2': 'Taipei',
};

export function regionName(region: string) {
    return regionNames[region] ?? region;
}

export function regionGroup(region: string): string {
    if (region.startsWith('us-') || region.startsWith('ca-') || region.startsWith('mx-') || region.startsWith('sa-')) {
        return 'Americas';
    }
    if (region.startsWith('eu-')) {
        return 'Europe';
    }
    if (region.startsWith('me-') || region.startsWith('il-') || region.startsWith('af-')) {
        return 'Middle East & Africa';
    }
    if (region.startsWith('ap-')) {
        return 'Asia Pacific';
    }

    return 'Other';
}

export function regionOptions(regions: string[]) {
    return regions.map((region) => ({
        value: region,
        label: regionName(region),
        detail: region,
        group: regionGroup(region),
    }));
}

export function day(value: string) {
    return dateFormat('en', { month: 'short', day: 'numeric' }).format(new Date(value));
}

/** The day of a date without a time, such as "2026-12-28", whatever the reader's time zone. */
export function dateDay(value: string) {
    return new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric', timeZone: 'UTC' }).format(new Date(value));
}

/** "Monday". */
export function weekday(value: string) {
    return dateFormat('en', { weekday: 'long' }).format(new Date(value));
}

/** "15 December 2026". */
export function longDay(value: string) {
    return dateFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(value));
}

function calendarDay(date: Date | number) {
    return dateFormat('en-CA', { year: 'numeric', month: '2-digit', day: '2-digit' }).format(date);
}

/** "Today, 09:12" or "Dec 5, 09:12". */
export function checked(value: string) {
    const today = calendarDay(new Date(value)) === calendarDay(Date.now());

    return `${today ? 'Today' : day(value)}, ${clock(value)}`;
}

/** "09:41" today, "Yesterday", then "Dec 5". */
export function when(value: string) {
    const date = calendarDay(new Date(value));

    if (date === calendarDay(Date.now())) {
        return clock(value);
    }

    return date === calendarDay(Date.now() - 86_400_000) ? 'Yesterday' : day(value);
}

export function fileSize(bytes: number) {
    return bytes < 1024 * 1024
        ? `${Math.max(1, Math.ceil(bytes / 1024))} KB`
        : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
