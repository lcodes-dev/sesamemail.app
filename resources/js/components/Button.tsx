import { Link } from '@inertiajs/react';
import type { ComponentProps } from 'react';

type Variant = 'primary' | 'secondary' | 'danger' | 'dashed';

const variants: Record<Variant, string> = {
    primary: 'bg-primary text-primary-ink shadow-button hover:bg-primary-soft',
    secondary: 'border border-line bg-transparent text-ink shadow-card hover:bg-fill',
    danger: 'border border-line bg-transparent text-bad shadow-card hover:bg-bad-bg',
    dashed: 'border border-dashed border-field bg-transparent text-ink hover:bg-fill',
};

export function buttonClass(variant: Variant = 'primary') {
    return `inline-flex h-9 cursor-pointer items-center justify-center gap-2 rounded-control px-3.5 text-[13.5px] font-semibold whitespace-nowrap no-underline hover:no-underline active:translate-y-0.5 active:shadow-none disabled:cursor-not-allowed disabled:opacity-45 ${variants[variant]}`;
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
