import { Link } from '@inertiajs/react';

import HeroIcon from '@/components/site/HeroIcon';

interface Props {
    title?: string;
    description?: React.ReactNode;
    secondaryHref?: string;
    secondaryLabel?: string;
    secondaryIcon?: React.ReactNode;
    id?: string;
    blobColors?: [string, string, string, string];
    ctasClassName?: string;
    children?: React.ReactNode;
}

const defaultBlobs: [string, string, string, string] = [
    'var(--p-blue)',
    'var(--p-rose)',
    'var(--p-teal)',
    'var(--p-lilac)',
];

const blobLayouts: React.CSSProperties[] = [
    { width: '140px', height: '186px', left: '120px', top: '40px', rotate: '-24deg' },
    { width: '90px', height: '120px', left: '190px', bottom: '30px', rotate: '18deg' },
    { width: '160px', height: '212px', right: '110px', bottom: '20px', rotate: '22deg' },
    { width: '70px', height: '94px', right: '200px', top: '50px', rotate: '-18deg' },
];

export default function CtaSection({
    title = "Bring your AWS. We'll bring the rest.",
    description = 'Everything unlocked for 7 days. No card needed to start.',
    secondaryHref = '/pricing',
    secondaryLabel = 'See pricing',
    secondaryIcon,
    id = 'ps-cta',
    blobColors = defaultBlobs,
    ctasClassName = 'ps-ctas',
    children,
}: Props) {
    return (
        <section id={id} className="ps-sec">
            <div className="wrap">
                <div className="cta-stage" id="cta-seed-stage">
                    {blobLayouts.map((layout, index) => (
                        <span
                            key={index}
                            className="blob"
                            style={{ '--c': blobColors[index], ...layout } as React.CSSProperties}
                        />
                    ))}
                    <span className="cta-seed">
                        <i />
                    </span>
                    <div className="cta-in">
                        <h2>{title}</h2>
                        <p>{description}</p>
                        <div className={ctasClassName}>
                            <Link href="/register" className="btn ink lg">
                                Start free trial <HeroIcon name="arrow-right" variant="mini" />
                            </Link>{' '}
                            <Link href={secondaryHref} className="btn ghost lg">
                                {secondaryIcon}
                                {secondaryLabel}
                            </Link>
                        </div>
                        {children}
                    </div>
                </div>
            </div>
        </section>
    );
}
