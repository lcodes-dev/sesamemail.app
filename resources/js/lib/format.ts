const dateTimeFormat = new Intl.DateTimeFormat('en', { dateStyle: 'medium', timeStyle: 'short' });

export function dateTime(value: string) {
    return dateTimeFormat.format(new Date(value));
}

const numberFormat = new Intl.NumberFormat('en', { maximumFractionDigits: 0 });

export function number(value: number) {
    return numberFormat.format(value);
}
