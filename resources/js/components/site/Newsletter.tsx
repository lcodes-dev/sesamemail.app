import { Form, Link, usePage } from '@inertiajs/react';

import HeroIcon from '@/components/site/HeroIcon';
import type { SharedProps } from '@/types';

/** The newsletter block above every public page's footer, shown once a newsletter list is set up. */
export default function Newsletter() {
    const page = usePage<SharedProps>();
    const done = page.flash.newsletter;

    if (!page.props.newsletter) {
        return null;
    }

    return (
        <section id="newsletter">
            <div className="wrap">
                <div className="nl-box">
                    <div className="nl-copy">
                        <span className="tile" style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}>
                            <HeroIcon name="envelope-open" />
                        </span>
                        <div>
                            <b>The Sesame newsletter</b>
                            <span className="t">Product news and email tips, about once a month.</span>
                        </div>
                    </div>
                    {done ? (
                        <div id="nl-done" role="status">
                            <span className="ok-check">
                                <HeroIcon name="check" variant="mini" />
                            </span>
                            <div>
                                <b>
                                    {done.confirm
                                        ? 'Check your inbox to confirm your subscription'
                                        : "You're subscribed"}
                                </b>
                                <span>
                                    {done.confirm ? (
                                        <>
                                            We sent a link to <em>{done.email}</em>.
                                        </>
                                    ) : (
                                        <>
                                            The next issue goes to <em>{done.email}</em>.
                                        </>
                                    )}
                                </span>
                            </div>
                        </div>
                    ) : (
                        <Form
                            action="/newsletter-subscriptions"
                            method="post"
                            options={{ preserveScroll: true }}
                            className="nl-form"
                        >
                            {({ errors, processing }) => (
                                <>
                                    <div className="nl-row">
                                        <label className="nl-input">
                                            <HeroIcon name="envelope" variant="mini" />
                                            <input
                                                type="email"
                                                name="email"
                                                required
                                                autoComplete="email"
                                                placeholder="you@company.com"
                                                aria-label="Email"
                                                aria-invalid={errors.email ? true : undefined}
                                            />
                                        </label>
                                        <button type="submit" className="btn honey" disabled={processing}>
                                            Subscribe
                                        </button>
                                    </div>
                                    {errors.email && <p className="nl-error">{errors.email}</p>}
                                    <p className="nl-note">
                                        By subscribing you agree to receive emails from Sesame Mail. Unsubscribe
                                        anytime. <Link href="/privacy">Privacy policy</Link>
                                    </p>
                                </>
                            )}
                        </Form>
                    )}
                </div>
            </div>
        </section>
    );
}
