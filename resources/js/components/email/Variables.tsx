import { useHttp } from '@inertiajs/react';
import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

import Button from '@/components/ui/Button';
import Field from '@/components/ui/Field';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

const width = 300;

/** Something an email can say about the person it goes to. */
interface Variable {
    name: string;
    label: string;
    sample: string;
    missing: number;
}

/** What a text can use when it isn't sent to contacts, put in as it is. */
export interface FixedVariable {
    text: string;
    label: string;
}

export interface VariableSource {
    /** Shows only what this list's people have. */
    list?: string | null;
    /** For emails an app sends, which can fill in names of its own. */
    app?: boolean;
    /** For emails written in HTML, which place the unsubscribe link themselves. */
    links?: boolean;
    fixed?: FixedVariable[];
}

const builtIn: Record<string, string> = { first_name: 'First name', name: 'Full name', email: 'Email address' };
const links = [
    { text: '{{ unsubscribe_url }}', label: 'Unsubscribe link' },
    { text: '{{ preferences_url }}', label: 'Email preferences link' },
];

const labelOf = (variable: Variable) => builtIn[variable.name] ?? variable.label;

/** A button that lists what can be filled in for each person, and puts it where the cursor was. */
export default function Variables({
    source,
    onInsert,
    onOpen,
    className = '',
}: {
    source: VariableSource;
    onInsert: (text: string) => void;
    /** Before the cursor leaves the text. */
    onOpen?: () => void;
    className?: string;
}) {
    const button = useRef<HTMLButtonElement>(null);
    const [position, setPosition] = useState<{ top?: number; bottom?: number; left: number } | null>(null);
    const open = () => {
        const rect = button.current?.getBoundingClientRect();
        if (position || !rect) {
            setPosition(null);
            return;
        }
        const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8));
        const below = window.innerHeight - rect.bottom;
        setPosition(
            below < 340 && rect.top > below
                ? { bottom: window.innerHeight - rect.top + 6, left }
                : { top: rect.bottom + 6, left },
        );
    };

    return (
        <>
            <button
                ref={button}
                type="button"
                aria-haspopup="dialog"
                aria-expanded={position !== null}
                onMouseDown={(event) => {
                    event.preventDefault();
                    onOpen?.();
                }}
                onClick={(event) => {
                    event.preventDefault();
                    open();
                }}
                className={`inline-flex h-7 flex-none cursor-pointer items-center gap-1.5 rounded-lg border-0 bg-transparent px-2 text-ui font-semibold text-ink-muted hover:bg-fill hover:text-ink aria-expanded:bg-fill aria-expanded:text-ink ${className}`}
            >
                <span aria-hidden className="font-mono text-xs">
                    {'{ }'}
                </span>
                Variables
            </button>
            {position &&
                createPortal(
                    <Popover
                        position={position}
                        button={button}
                        source={source}
                        onClose={() => setPosition(null)}
                        onInsert={(text) => {
                            setPosition(null);
                            onInsert(text);
                        }}
                    />,
                    document.body,
                )}
        </>
    );
}

function Popover({
    position,
    button,
    source,
    onClose,
    onInsert,
}: {
    position: React.CSSProperties;
    button: React.RefObject<HTMLButtonElement | null>;
    source: VariableSource;
    onClose: () => void;
    onInsert: (text: string) => void;
}) {
    const box = useRef<HTMLDivElement>(null);
    const { found, failed } = useVariables(source);
    const [chosen, setChosen] = useState<Variable | null>(null);

    useEffect(() => {
        const outside = (target: EventTarget | null) =>
            !box.current?.contains(target as Node) && !button.current?.contains(target as Node);
        const press = (event: Event) => outside(event.target) && onClose();
        const escape = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.stopPropagation();
                onClose();
            }
        };
        document.addEventListener('mousedown', press, true);
        window.addEventListener('scroll', press, true);
        window.addEventListener('keydown', escape, true);
        return () => {
            document.removeEventListener('mousedown', press, true);
            window.removeEventListener('scroll', press, true);
            window.removeEventListener('keydown', escape, true);
        };
    }, [button, onClose]);

    const row = (key: string, label: string, detail: string, press: () => void) => (
        <button
            key={key}
            type="button"
            onClick={press}
            className="flex cursor-pointer items-baseline gap-3 rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-ui hover:bg-fill focus-visible:bg-fill"
        >
            <span className="flex-none font-semibold text-ink">{label}</span>
            <span className="ml-auto min-w-0 truncate text-ink-muted">{detail}</span>
        </button>
    );

    return (
        <div
            ref={box}
            role="group"
            aria-label="Variables"
            style={{ ...position, width }}
            onClick={(event) => event.stopPropagation()}
            className="fixed z-[70] flex max-h-80 flex-col overflow-y-auto rounded-control border border-line bg-surface p-1 shadow-float"
        >
            {chosen ? (
                <Fallback
                    variable={chosen}
                    people={found?.people ?? 0}
                    onBack={() => setChosen(null)}
                    onInsert={onInsert}
                />
            ) : (
                <>
                    <p className="m-0 px-2.5 pt-1.5 pb-1 text-xs text-ink-muted">Filled in for each person.</p>
                    {source.fixed?.map(({ text, label }) => row(text, label, '', () => onInsert(text)))}
                    {failed && <p className="m-0 px-2.5 py-2 text-ui text-bad">They didn’t load. Try again.</p>}
                    {!source.fixed && !found && !failed && (
                        <p className="m-0 px-2.5 py-2 text-ui text-ink-muted">Loading…</p>
                    )}
                    {found?.variables.map((variable) =>
                        row(variable.name, labelOf(variable), variable.sample || 'Nobody has one yet', () =>
                            variable.name === 'email' ? onInsert('{{ email }}') : setChosen(variable),
                        ),
                    )}
                    {found &&
                        source.links &&
                        links.map(({ text, label }) => row(text, label, '', () => onInsert(text)))}
                    {found &&
                        source.app &&
                        row('app', 'Something your app sends', '', () =>
                            setChosen({ name: '', label: '', sample: '', missing: 0 }),
                        )}
                </>
            )}
        </div>
    );
}

/** Asks what to say to people without a value, so nobody gets "Hi ,". */
function Fallback({
    variable,
    people,
    onBack,
    onInsert,
}: {
    variable: Variable;
    people: number;
    onBack: () => void;
    onInsert: (text: string) => void;
}) {
    const own = variable.name === '';
    const [name, setName] = useState(variable.name);
    const [instead, setInstead] = useState(variable.name === 'first_name' || variable.name === 'name' ? 'there' : '');
    const usable = /^[A-Za-z_][A-Za-z0-9_]*$/.test(name);
    const add = () => {
        const text = instead.trim().replaceAll('"', "'").replaceAll('\\', '');
        onInsert(text ? `{{ ${name} | default("${text}") }}` : `{{ ${name} }}`);
    };
    const enter = (event: React.KeyboardEvent) => {
        if (event.key === 'Enter') {
            event.preventDefault();
            if (usable) {
                add();
            }
        }
    };

    return (
        <div className="flex flex-col gap-3 p-2.5" onKeyDown={enter}>
            {own ? (
                <Field
                    label="Its name in your app’s data"
                    autoFocus
                    mono
                    placeholder="order_number"
                    value={name}
                    onChange={(event) => setName(event.target.value.replaceAll(' ', '_'))}
                    error={name !== '' && !usable ? 'Use letters, digits and _.' : undefined}
                />
            ) : (
                <b className="text-ui">{labelOf(variable)}</b>
            )}
            <Field
                label="If there’s none, write"
                autoFocus={!own}
                placeholder="Nothing"
                value={instead}
                onChange={(event) => setInstead(event.target.value)}
                hint={
                    variable.missing > 0 &&
                    `${number(variable.missing)} of ${number(people)} ${people === 1 ? 'person has' : 'people have'} none.`
                }
            />
            <div className="flex justify-between gap-2">
                <Button type="button" variant="secondary" onClick={onBack}>
                    Back
                </Button>
                <Button type="button" disabled={!usable} onClick={add}>
                    Add
                </Button>
            </div>
        </div>
    );
}

function useVariables({ list, fixed }: VariableSource) {
    const { base } = useWorkspace();
    const http = useHttp<Record<string, never>, { people: number; variables: Variable[] }>({});
    const [failed, setFailed] = useState(false);
    const wanted = !fixed;
    const load = useEffectEvent(() => {
        http.get(`${base}/email-variables${list ? `?list=${list}` : ''}`).catch(() => setFailed(true));
    });

    useEffect(() => {
        if (wanted) {
            load();
        }
    }, [wanted]);

    return { found: http.response, failed };
}
