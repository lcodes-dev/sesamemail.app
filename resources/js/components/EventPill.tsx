import Pill, { type Tone } from '@/components/Pill';

const tones: Record<string, Tone> = {
    delivery: 'ok',
    open: 'info',
    click: 'info',
    delivery_delay: 'warn',
    bounce: 'bad',
    complaint: 'bad',
    reject: 'bad',
    rendering_failure: 'bad',
};

export function eventLabel(type: string) {
    return (type.charAt(0).toUpperCase() + type.slice(1)).replace('_', ' ');
}

export default function EventPill({ type }: { type: string }) {
    return <Pill tone={tones[type] ?? 'neutral'}>{eventLabel(type)}</Pill>;
}
