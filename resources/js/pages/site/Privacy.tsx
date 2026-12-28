import SiteLayout from '@/layouts/SiteLayout';

export default function Privacy() {
    return (
        <SiteLayout page="privacy">
            <div>
                <section id="legal-head" className="legal">
                    <span className="legal-label">Legal</span>
                    <h1 className="legal-title">Privacy policy</h1>
                    <p className="updated">Last updated: 15 December 2026</p>
                    <div className="summary">
                        <h2>The short version</h2>
                        <ul>
                            <li>
                                <span className="pip" />
                                We collect what we need to run Sesame Mail: your account, your workspace, billing and
                                basic usage.
                            </li>
                            <li>
                                <span className="pip" />
                                Email goes through your own AWS account. For the email and contacts in your workspace,
                                you're in charge and we act on your behalf.
                            </li>
                            <li>
                                <span className="pip" />
                                No tracking cookies, no selling your data, no ads.
                            </li>
                            <li>
                                <span className="pip" />
                                You can access, correct, export or delete your data at any time.
                            </li>
                        </ul>
                    </div>
                </section>
                <section id="legal-body" className="legal">
                    <div className="lsec" id="s1">
                        <h2>
                            <span className="n">01</span>Who we are and how to reach us
                        </h2>
                        <p>
                            Sesame Mail (sesamemail.app) is run by Lorenzo Cattaneo, sole trader (ditta individuale),
                            Viale Monza 150, 20127 Milano (MI), Italy, VAT IT01677710194. We are the data controller for
                            your account data.
                        </p>
                        <p>
                            For anything about this policy or your data, email{' '}
                            <a className="ln" href="mailto:contact@sesamemail.app">
                                contact@sesamemail.app
                            </a>
                            .
                        </p>
                    </div>
                    <div className="lsec" id="s2">
                        <h2>
                            <span className="n">02</span>What we collect
                        </h2>
                        <p>We only collect what we need to provide the service:</p>
                        <ul className="dl">
                            <li>
                                <b>Account details:</b> your name and email address.
                            </li>
                            <li>
                                <b>Workspace data you add:</b> domains, templates, contacts and messages.
                            </li>
                            <li>
                                <b>Billing details:</b> handled by Creem, our merchant of record. We never see your card
                                number.
                            </li>
                            <li>
                                <b>Usage analytics and error reports:</b> how the site and app are used and what goes
                                wrong, so we can fix and improve them. Both run on our own server in the EU, so no third
                                party receives them, and analytics are cookie-free: we use no tracking cookies.
                            </li>
                        </ul>
                    </div>
                    <div className="lsec" id="s3">
                        <h2>
                            <span className="n">03</span>Email you send and receive
                        </h2>
                        <p>Sesame Mail sends and receives through your own Amazon SES account.</p>
                        <p>
                            Email you send is held only until it's handed to Amazon SES, at most 24 hours. After that we
                            keep its delivery details: sender, recipients, status and events such as delivered or
                            bounced.
                        </p>
                        <p>
                            Email you receive is stored in a private S3 bucket in your AWS account for one year. We also
                            keep a copy of each conversation (sender, recipients, subject, message text and attachment
                            names), with your team's replies, the files attached to them, and notes, so you can read and
                            answer it in Sesame Mail.
                        </p>
                        <p>Contacts, lists, templates and campaigns are stored with us.</p>
                        <p>
                            For that data, you are the controller and we process it on your behalf, only to provide the
                            service you've asked for.
                        </p>
                    </div>
                    <div className="lsec" id="s4">
                        <h2>
                            <span className="n">04</span>How we use it
                        </h2>
                        <p>
                            We use your data to run and support the service, to bill you, and to keep Sesame Mail and
                            your workspace secure.
                        </p>
                        <p>
                            With your consent (an unticked box at sign-up or in your account settings) we may email you
                            product news and tips. You can unsubscribe from any of these emails or turn it off in your
                            account settings at any time.
                        </p>
                        <p>
                            Our legal bases: to provide the service you signed up for (contract), to keep it secure and
                            improve it (legitimate interests), and product emails only with your consent.
                        </p>
                        <p>We don't sell your data, and we don't use it for advertising.</p>
                    </div>
                    <div className="lsec" id="s5">
                        <h2>
                            <span className="n">05</span>Where it's stored
                        </h2>
                        <p>
                            Sesame Mail and its database are hosted on Laravel Cloud in the EU. The originals of
                            received emails stay in your own AWS account, in the regions you choose. Analytics and error
                            tracking run on our own server in the EU.
                        </p>
                    </div>
                    <div className="lsec" id="s6">
                        <h2>
                            <span className="n">06</span>Subprocessors
                        </h2>
                        <p>We use a small number of providers to run Sesame Mail:</p>
                        <div className="subs">
                            <div className="row hd">
                                <span>Provider</span>
                                <span>What for</span>
                            </div>
                            <div className="row">
                                <span className="nm">
                                    <i style={{ background: '#f6d58a' }} />
                                    Amazon Web Services
                                </span>
                                <span>Sending and receiving email, in your own AWS account</span>
                            </div>
                            <div className="row">
                                <span className="nm">
                                    <i style={{ background: '#b7dcd3' }} />
                                    Creem
                                </span>
                                <span>Billing, as merchant of record</span>
                            </div>
                            <div className="row">
                                <span className="nm">
                                    <i style={{ background: '#dccbe8' }} />
                                    Laravel Cloud
                                </span>
                                <span>Hosting, in the EU</span>
                            </div>
                        </div>
                    </div>
                    <div className="lsec" id="s7">
                        <h2>
                            <span className="n">07</span>How long we keep it
                        </h2>
                        <p>
                            While your account exists. When you delete a contact, a workspace or your account, we delete
                            it from our database, usually straight away and always within 30 days.
                        </p>
                    </div>
                    <div className="lsec" id="s8">
                        <h2>
                            <span className="n">08</span>Your rights
                        </h2>
                        <p>
                            You can access, correct, export or delete your data, withdraw your consent, and object to
                            how we use it. To do any of these, email{' '}
                            <a className="ln" href="mailto:contact@sesamemail.app">
                                contact@sesamemail.app
                            </a>
                            .
                        </p>
                        <p>
                            You can also complain to your data protection authority. In Italy, that's the Garante per la
                            protezione dei dati personali.
                        </p>
                    </div>
                    <div className="lsec" id="s9">
                        <h2>
                            <span className="n">09</span>Changes
                        </h2>
                        <p>
                            We may update this policy from time to time. When we do, we'll change the "Last updated"
                            date at the top, and let you know about significant changes.
                        </p>
                    </div>
                </section>
            </div>
        </SiteLayout>
    );
}
