import { Link } from '@inertiajs/react';
import type { ComponentProps } from 'react';

type Variant = 'primary' | 'secondary' | 'danger' | 'dashed';

const variants: Record<Variant, string> = {
    primary: 'bg-ink text-white border border-ink hover:bg-ink/90',
    secondary: 'bg-surface text-ink border border-field hover:bg-subtle',
    danger: 'bg-surface text-bad border border-field hover:bg-bad-bg',
    dashed: 'bg-surface text-ink border border-dashed border-[#c9c7c0] hover:bg-subtle',
};

export function buttonClass(variant: Variant = 'primary') {
    return `inline-flex h-[34px] items-center justify-center gap-2 rounded-control px-3.5 text-[13px] font-medium whitespace-nowrap no-underline hover:no-underline cursor-pointer disabled:cursor-default disabled:opacity-50 ${variants[variant]}`;
}

export default function Button({
    variant = 'primary',
    className = '',
    type = 'button',
    ...props
}: ComponentProps<'button'> & { variant?: Variant }) {
    return <button type={type} className={`${buttonClass(variant)} ${className}`} {...props} />;
}

export function ButtonLink({
    variant = 'primary',
    className = '',
    ...props
}: ComponentProps<typeof Link> & { variant?: Variant }) {
    return <Link className={`${buttonClass(variant)} ${className}`} {...props} />;
}
