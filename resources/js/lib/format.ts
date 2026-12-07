const dateTimeFormat = new Intl.DateTimeFormat('en', { dateStyle: 'medium', timeStyle: 'short' });

export function dateTime(value: string) {
    return dateTimeFormat.format(new Date(value));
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

const clockFormat = new Intl.DateTimeFormat('en', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

export function clock(value: string) {
    return clockFormat.format(new Date(value));
}

const regionNames: Record<string, string> = {
    'us-east-1': 'N. Virginia',
    'us-east-2': 'Ohio',
    'us-west-1': 'N. California',
    'us-west-2': 'Oregon',
    'ca-central-1': 'Canada',
    'eu-west-1': 'Ireland',
    'eu-west-2': 'London',
    'eu-west-3': 'Paris',
    'eu-central-1': 'Frankfurt',
    'eu-north-1': 'Stockholm',
    'eu-south-1': 'Milan',
    'ap-south-1': 'Mumbai',
    'ap-southeast-1': 'Singapore',
    'ap-southeast-2': 'Sydney',
    'ap-northeast-1': 'Tokyo',
    'ap-northeast-2': 'Seoul',
    'sa-east-1': 'São Paulo',
};

export function regionName(region: string) {
    return regionNames[region] ?? region;
}

const dayFormat = new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric' });

export function day(value: string) {
    return dayFormat.format(new Date(value));
}

/** "Today, 09:12" or "Dec 5, 09:12". */
export function checked(value: string) {
    const date = new Date(value);
    const today = date.toDateString() === new Date().toDateString();

    return `${today ? 'Today' : day(value)}, ${clock(value)}`;
}
