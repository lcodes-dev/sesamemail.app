import { Link } from '@inertiajs/react';

import SiteLayout from '@/layouts/SiteLayout';

export default function Terms() {
    return (
        <SiteLayout page="terms">
            <main id="legal">
                <span className="legal-label">Legal</span>
                <h1>Terms of Service</h1>
                <p className="updated">Last updated: 15 December 2026</p>
                <section id="summary">
                    <h2>The short version</h2>
                    <ul>
                        <li>
                            <span className="pip" />
                            Sesame Mail runs on your own Amazon SES account. You pay us a flat plan fee and pay AWS
                            directly for sending.
                        </li>
                        <li>
                            <span className="pip" />
                            Your emails, contacts and templates stay yours.
                        </li>
                        <li>
                            <span className="pip" />
                            Follow the Acceptable Use Policy and keep your account secure. You can cancel anytime.
                        </li>
                        <li>
                            <span className="pip" />
                            If a trial ends or a payment fails, sending pauses but your data is kept.
                        </li>
                    </ul>
                </section>
                <ol className="terms">
                    <li id="s-who">
                        <h2>Who we are</h2>
                        <p>
                            Sesame Mail is provided by Lorenzo Cattaneo, a sole trader (ditta individuale) based at
                            Viale Monza 150, 20127 Milano (MI), Italy, VAT IT01677710194. “We” and “us” mean Lorenzo
                            Cattaneo. “You” means the person or organisation using Sesame Mail.
                        </p>
                    </li>
                    <li id="s-service">
                        <h2>The service</h2>
                        <p>
                            Sesame Mail sends and receives email and runs campaigns through your own Amazon SES account.
                            You keep your AWS account and you’re responsible for it, including AWS’s charges and AWS’s
                            own terms. We never modify your existing SES identities.
                        </p>
                    </li>
                    <li id="s-account">
                        <h2>Your account and trial</h2>
                        <p>
                            New workspaces start with a 7-day free trial with everything unlocked, and no card is
                            needed. You’re responsible for who on your team has access to your workspace and for what
                            they do with it.
                        </p>
                    </li>
                    <li id="s-billing">
                        <h2>Plans and billing</h2>
                        <p>
                            Plans are billed monthly or yearly by Creem, our merchant of record. AWS bills you
                            separately for sending. You can cancel anytime; cancelling takes effect at the end of the
                            period you’ve already paid for.
                        </p>
                    </li>
                    <li id="s-use">
                        <h2>Acceptable use</h2>
                        <p>
                            You must follow our <Link href="/acceptable-use">Acceptable Use Policy</Link>. In short:
                            send only email people expect from you, and don’t use Sesame Mail for anything unlawful or
                            harmful.
                        </p>
                    </li>
                    <li id="s-content">
                        <h2>Your content</h2>
                        <p>
                            Your emails, contacts and templates stay yours. We only process them to run the service for
                            you, and we don’t use them for anything else.
                        </p>
                    </li>
                    <li id="s-pausing">
                        <h2>Pausing and ending</h2>
                        <p>
                            When your trial ends without a plan, or a payment fails, sending and campaigns pause and
                            your data is kept. We may suspend workspaces that break these terms. You can delete your
                            workspace at any time.
                        </p>
                    </li>
                    <li id="s-liability">
                        <h2>Disclaimers and liability</h2>
                        <p>
                            Sesame Mail is provided “as is”, without warranties of any kind. To the extent the law
                            allows, our total liability to you is limited to the fees you paid us in the 12 months
                            before the claim. Nothing in these terms limits rights you have as a consumer that the law
                            doesn’t allow us to limit.
                        </p>
                    </li>
                    <li id="s-changes">
                        <h2>Changes to these terms</h2>
                        <p>
                            We may update these terms from time to time. When we make a meaningful change, we’ll update
                            the date at the top and let you know before it takes effect. If you keep using Sesame Mail
                            after that, you accept the new terms.
                        </p>
                    </li>
                    <li id="s-law">
                        <h2>Governing law</h2>
                        <p>
                            These terms are governed by Italian law, and the courts of Milan, Italy, have jurisdiction.
                            If you use Sesame Mail as a consumer, you keep the protections of the laws of the country
                            where you live, and you can also bring a claim there.
                        </p>
                    </li>
                    <li id="s-contact">
                        <h2>Contact</h2>
                        <p>
                            Questions about these terms? Write to us at{' '}
                            <a href="mailto:contact@sesamemail.app">contact@sesamemail.app</a>.
                        </p>
                    </li>
                </ol>
            </main>
        </SiteLayout>
    );
}
