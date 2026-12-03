const dateTimeFormat = new Intl.DateTimeFormat('en', { dateStyle: 'medium', timeStyle: 'short' });

export function dateTime(value: string) {
    return dateTimeFormat.format(new Date(value));
}
