const labels: Record<string, string> = {
    'email.sent': 'Email sent',
    'email.delivered': 'Email delivered',
    'email.delivery_delayed': 'Email delayed',
    'email.bounced': 'Email bounced',
    'email.complained': 'Marked as spam',
    'email.rejected': 'Email rejected',
    'email.failed': 'Email failed',
    'email.opened': 'Email opened',
    'email.clicked': 'Link clicked',
    'contact.subscribed': 'Contact subscribed',
    'contact.confirmed': 'Subscription confirmed',
    'contact.unsubscribed': 'Contact unsubscribed',
    'inbound.received': 'Email received',
    'campaign.started': 'Campaign started',
    'campaign.paused': 'Campaign paused',
    'campaign.completed': 'Campaign finished',
    'deliverability.provider_status_changed': 'Delivery at a provider changed',
    google: 'Gmail and Google',
    microsoft: 'Outlook and Microsoft',
    yahoo: 'Yahoo and AOL',
    apple: 'iCloud',
    libero: 'Libero',
    gmx: 'GMX and Web.de',
    orange: 'Orange',
    laposte: 'La Poste',
    t_online: 'T-Online',
    other: 'Others',
    send: 'Sending',
    marketing: 'Lists and contacts',
    'webhooks:manage': 'Webhooks',
    'events:write': 'Events',
    'stats:read': 'Stats',
};

/** How a value the database keeps in lowercase reads to a person. */
export function label(value: string) {
    if (labels[value]) {
        return labels[value];
    }
    const words = value.replaceAll('_', ' ');

    return words.charAt(0).toUpperCase() + words.slice(1);
}
