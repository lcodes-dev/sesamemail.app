const globe = (
    <>
        <circle cx="12" cy="12" r="9" />
        <path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18" />
    </>
);

const shield = (
    <>
        <path d="M12 3 4.5 6v5.5c0 4.5 3.2 8 7.5 9.5 4.3-1.5 7.5-5 7.5-9.5V6z" />
        <path d="m9 12 2 2 4-4" />
    </>
);

const paths = {
    overview: (
        <>
            <path d="M3 13h5l2 3h4l2-3h5" />
            <path d="M5 5h14l2 8v6H3v-6z" />
        </>
    ),
    senders: globe,
    inbox: (
        <>
            <path d="M3 14h5l2 3h4l2-3h5v6H3z" />
            <path d="M12 3v9M8.5 8.5 12 12l3.5-3.5" />
        </>
    ),
    plus: <path d="M12 5v14M5 12h14" />,
    events: <path d="M3 12h4l3-8 4 16 3-8h4" />,
    developers: <path d="M8 7l-5 5 5 5M16 7l5 5-5 5M13.5 4l-3 16" />,
    settings: (
        <>
            <path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z" />
            <circle cx="12" cy="12" r="3" />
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
    search: (
        <>
            <circle cx="11" cy="11" r="7" />
            <path d="M20 20l-3.5-3.5" />
        </>
    ),
    menu: <path d="M4 7h16M4 12h16M4 17h16" />,
    paperclip: <path d="M20 11.5l-8 8a5 5 0 0 1-7-7l8.5-8.5a3.3 3.3 0 0 1 4.7 4.7L9.7 17a1.7 1.7 0 0 1-2.4-2.4L15 7" />,
    close: <path d="M6 6l12 12M18 6L6 18" />,
    moon: <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" />,
    sun: (
        <>
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        </>
    ),
    check: <path d="M5 12.5l4.5 4.5L19 7.5" />,
    pause: <path d="M9 5v14M15 5v14" />,
    lock: (
        <>
            <rect x="5" y="11" width="14" height="9" rx="2" />
            <path d="M8 11V8a4 4 0 0 1 8 0v3" />
        </>
    ),
    'chevron-down': <path d="M6 9l6 6 6-6" />,
    'chevron-right': <path d="M9 6l6 6-6 6" />,
    'chevron-up': <path d="M6 15l6-6 6 6" />,
    sort: <path d="M7 4v16M3.5 7.5 7 4l3.5 3.5M17 20V4M13.5 16.5 17 20l3.5-3.5" />,
    reply: <path d="M9 14 4 9l5-5M4 9h10a6 6 0 0 1 6 6v5" />,
    archive: (
        <>
            <rect x="3" y="4" width="18" height="5" rx="1" />
            <path d="M5 9v10h14V9M10 13h4" />
        </>
    ),
    automations: (
        <>
            <circle cx="6" cy="5.5" r="2.5" />
            <circle cx="6" cy="18.5" r="2.5" />
            <circle cx="18" cy="12" r="2.5" />
            <path d="M6 8v8M6 12h9.5" />
        </>
    ),
    mail: (
        <>
            <rect x="3" y="5" width="18" height="14" rx="2" />
            <path d="m3.5 6.5 8.5 7 8.5-7" />
        </>
    ),
    spam: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M5.6 5.6l12.8 12.8" />
        </>
    ),
    person: (
        <>
            <circle cx="12" cy="8" r="4" />
            <path d="M4 21a8 8 0 0 1 16 0" />
        </>
    ),
    deliverability: shield,
    shield,
    clock: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M12 7v5l3 2" />
        </>
    ),
    copy: (
        <>
            <rect x="9" y="9" width="11" height="11" rx="2" />
            <path d="M5 15V5a2 2 0 0 1 2-2h8" />
        </>
    ),
    expand: <path d="M8 9l4-4 4 4M8 15l4 4 4-4" />,
    send: <path d="M21 3 10 14M21 3l-7 18-4-7-7-4z" />,
    key: (
        <>
            <circle cx="8" cy="15" r="4" />
            <path d="m11 12 9-9M17 6l3 3M15 8l2 2" />
        </>
    ),
    chat: <path d="M4 5h16v11H9l-5 4z" />,
    star: <path d="m12 3.5 2.6 5.3 5.9.9-4.3 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.3-4.1 5.9-.9z" />,
    sparkle: <path d="M12 3c.6 4.2 2.8 6.4 7 7-4.2.6-6.4 2.8-7 7-.6-4.2-2.8-6.4-7-7 4.2-.6 6.4-2.8 7-7z" />,
    card: (
        <>
            <rect x="3" y="5.5" width="18" height="13" rx="2" />
            <path d="M3 10h18M7 15h3" />
        </>
    ),
    refresh: <path d="M20 11a8 8 0 0 0-14.6-4.4M4 4v4h4M4 13a8 8 0 0 0 14.6 4.4M20 20v-4h-4" />,
    info: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M12 11v5M12 8h.01" />
        </>
    ),
    arrow: <path d="M5 12h14M13 6l6 6-6 6" />,
    external: <path d="M14 4h6v6M20 4l-9 9M18 14v5H5V6h5" />,
    globe,
    bold: <path d="M7 5h6a3.5 3.5 0 0 1 0 7H7zM7 12h7a3.5 3.5 0 0 1 0 7H7z" />,
    link: (
        <>
            <path d="M10 14a4 4 0 0 0 6 .4l3-3a4 4 0 0 0-5.7-5.7l-1.2 1.2" />
            <path d="M14 10a4 4 0 0 0-6-.4l-3 3a4 4 0 0 0 5.7 5.7l1.2-1.2" />
        </>
    ),
    image: (
        <>
            <rect x="3" y="4.5" width="18" height="15" rx="2" />
            <path d="m3.5 17 5-5 4 4 3-3 5 5M15.5 9h.01" />
        </>
    ),
    'user-plus': (
        <>
            <circle cx="10" cy="8" r="4" />
            <path d="M2.5 21a7.5 7.5 0 0 1 15 0M19 6v6M16 9h6" />
        </>
    ),
    split: <path d="M12 21v-7M12 14c0-4-6-3-6-10M12 14c0-4 6-3 6-10M3 7l3-3 3 3M15 7l3-3 3 3" />,
    flag: <path d="M6 21V4M6 5c4-2.5 8 2.5 12 0v9c-4 2.5-8-2.5-12 0" />,
    undo: <path d="M9 14 4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3" />,
    pencil: (
        <>
            <path d="M17 3a2.85 2.85 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5z" />
            <path d="m15 5 4 4" />
        </>
    ),
    filter: <path d="M3 5h18l-7 8v6l-4-2v-4z" />,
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
