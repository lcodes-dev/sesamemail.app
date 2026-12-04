const paths = {
    overview: (
        <>
            <path d="M3 13h5l2 3h4l2-3h5" />
            <path d="M5 5h14l2 8v6H3v-6z" />
        </>
    ),
    senders: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18" />
        </>
    ),
    keys: (
        <>
            <circle cx="8" cy="14" r="4" />
            <path d="M11 11l9-9M17 5l2 2M15 7l2 2" />
        </>
    ),
    direct: <path d="M21 3 10 14M21 3l-7 18-4-7-7-4z" />,
    regions: (
        <>
            <path d="M12 21s-7-6.2-7-11.5a7 7 0 0 1 14 0C19 14.8 12 21 12 21z" />
            <circle cx="12" cy="9.5" r="2.5" />
        </>
    ),
    events: <path d="M3 12h4l3-8 4 16 3-8h4" />,
    suppressions: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M5.6 5.6l12.8 12.8" />
        </>
    ),
    webhooks: (
        <>
            <circle cx="6" cy="17" r="3" />
            <circle cx="18" cy="17" r="3" />
            <circle cx="12" cy="6" r="3" />
            <path d="M9 17h6M10.5 8.6 7.5 14.4M13.5 8.6l3 5.8" />
        </>
    ),
    settings: (
        <>
            <circle cx="12" cy="12" r="3" />
            <path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M4.9 19.1L7 17M17 7l2.1-2.1" />
        </>
    ),
    templates: (
        <>
            <path d="M6 3h9l4 4v14H6z" />
            <path d="M14 3v5h5M9 13h7M9 17h5" />
        </>
    ),
    campaigns: (
        <>
            <path d="M4 10v4l12 5V5L4 10z" />
            <path d="M16 9a3 3 0 0 1 0 6M7 14.5 8.5 20" />
        </>
    ),
    audience: (
        <>
            <circle cx="9" cy="8" r="3.5" />
            <path d="M2.5 20a6.5 6.5 0 0 1 13 0M16 4.5a3.5 3.5 0 0 1 0 7M18 14a6.5 6.5 0 0 1 3.5 6" />
        </>
    ),
    moon: <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" />,
    sun: (
        <>
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        </>
    ),
};

export type IconName = keyof typeof paths;

export default function Icon({ name, className = '' }: { name: IconName; className?: string }) {
    return (
        <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
            className={className}
        >
            {paths[name]}
        </svg>
    );
}
