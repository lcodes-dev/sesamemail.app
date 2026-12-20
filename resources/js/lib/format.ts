/** "Dec 5 · 21:42". */
export function dateTime(value: string) {
    return `${day(value)} · ${clock(value)}`;
}

const numberFormat = new Intl.NumberFormat('en', { maximumFractionDigits: 0 });

export function number(value: number) {
    return numberFormat.format(value);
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

const clockFormat = new Intl.DateTimeFormat('en', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

export function clock(value: string) {
    return clockFormat.format(new Date(value));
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

const dayFormat = new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric' });

export function day(value: string) {
    return dayFormat.format(new Date(value));
}

const longDayFormat = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' });

/** "15 December 2026". */
export function longDay(value: string) {
    return longDayFormat.format(new Date(value));
}

/** "Today, 09:12" or "Dec 5, 09:12". */
export function checked(value: string) {
    const date = new Date(value);
    const today = date.toDateString() === new Date().toDateString();

    return `${today ? 'Today' : day(value)}, ${clock(value)}`;
}

/** "09:41" today, "Yesterday", then "Dec 5". */
export function when(value: string) {
    const date = new Date(value);
    const yesterday = new Date(Date.now() - 86_400_000);

    if (date.toDateString() === new Date().toDateString()) {
        return clock(value);
    }

    return date.toDateString() === yesterday.toDateString() ? 'Yesterday' : day(value);
}
