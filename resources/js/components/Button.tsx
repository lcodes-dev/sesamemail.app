import { Link } from '@inertiajs/react';
import type { ComponentProps } from 'react';

type Variant = 'primary' | 'secondary' | 'danger' | 'dashed';
type Size = 'md' | 'sm';

const variants: Record<Variant, string> = {
    primary: 'bg-primary text-primary-ink shadow-button hover:bg-primary-soft',
    secondary: 'border border-line bg-transparent text-ink shadow-card hover:bg-fill',
    danger: 'border border-line bg-transparent text-bad shadow-card hover:bg-bad-bg',
    dashed: 'border border-dashed border-field bg-transparent text-ink hover:bg-fill',
};

const sizes: Record<Size, string> = {
    md: 'h-9 gap-2 px-3.5 text-[13.5px]',
    sm: 'h-7.5 gap-1.5 px-2.5 text-[12.5px]',
};

export function buttonClass(variant: Variant = 'primary', size: Size = 'md') {
    return `inline-flex cursor-pointer items-center justify-center rounded-control font-semibold whitespace-nowrap no-underline hover:no-underline active:translate-y-0.5 active:shadow-none disabled:cursor-not-allowed disabled:opacity-45 ${sizes[size]} ${variants[variant]}`;
}

export default function Button({
    variant = 'primary',
    size = 'md',
    className = '',
    type = 'button',
    ...props
}: ComponentProps<'button'> & { variant?: Variant; size?: Size }) {
    return <button type={type} className={`${buttonClass(variant, size)} ${className}`} {...props} />;
}

export function ButtonLink({
    variant = 'primary',
    size = 'md',
    className = '',
    ...props
}: Omit<ComponentProps<typeof Link>, 'size'> & { variant?: Variant; size?: Size }) {
    return <Link className={`${buttonClass(variant, size)} ${className}`} {...props} />;
}
