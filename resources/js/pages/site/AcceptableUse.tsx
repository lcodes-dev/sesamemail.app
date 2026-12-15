import SiteLayout from '@/layouts/SiteLayout';

export default function AcceptableUse() {
    return (
        <SiteLayout page="aup">
            <main className="legal">
                <div id="legal-head">
                    <div className="legal-kicker">Legal</div>
                    <h1>Acceptable use policy</h1>
                    <p className="legal-date">Last updated: 15 December 2026</p>
                    <div className="legal-summary">
                        <b>The short version:</b> you send from your own Amazon SES account, but spam hurts everyone:
                        your sender reputation, your recipients, and every other team sending email. Only email people
                        who asked to hear from you, make it easy for them to leave, and never send anything harmful.
                    </div>
                </div>
                <div id="legal-body">
                    <section className="legal-sec" id="sec-permission">
                        <h2>
                            <span className="n">01</span>Only send to people who asked
                        </h2>
                        <p>
                            Sesame is for permission-based email. Everyone you send marketing email to should have
                            signed up or otherwise clearly agreed to hear from you.
                        </p>
                        <ul>
                            <li>No bought, rented or shared lists.</li>
                            <li>No addresses scraped from websites or other sources.</li>
                            <li>
                                Transactional email (receipts, password resets) goes only to people who use your
                                product.
                            </li>
                        </ul>
                    </section>
                    <section className="legal-sec" id="sec-unsubscribe">
                        <h2>
                            <span className="n">02</span>Make leaving easy
                        </h2>
                        <p>
                            Every marketing email needs a working unsubscribe link. Sesame adds unsubscribe and
                            preference pages to your campaigns for you.
                        </p>
                        <ul>
                            <li>Don't remove or hide the unsubscribe link.</li>
                            <li>Honour every unsubscribe, and don't add people back without their permission.</li>
                        </ul>
                    </section>
                    <section className="legal-sec" id="sec-never">
                        <h2>
                            <span className="n">03</span>Never send
                        </h2>
                        <ul>
                            <li>
                                Phishing, or anything that tries to collect passwords or payment details under false
                                pretences.
                            </li>
                            <li>Malware, or links to it.</li>
                            <li>Deceptive content, such as misleading subject lines or false sender details.</li>
                            <li>Illegal content of any kind.</li>
                            <li>Anything that impersonates another person, company or brand.</li>
                        </ul>
                    </section>
                    <section className="legal-sec" id="sec-health">
                        <h2>
                            <span className="n">04</span>Keep your sending healthy
                        </h2>
                        <p>
                            Keep your bounce and complaint rates within Amazon SES's limits. High rates put your SES
                            account at risk, and they're usually a sign that something above isn't being followed.
                        </p>
                        <p>
                            Sesame's safeguards help: warm-up for new domains, suppressions for addresses that bounced
                            or complained, and handling for SES sending blocks. They support good practice, they don't
                            replace it.
                        </p>
                    </section>
                    <section className="legal-sec" id="sec-law">
                        <h2>
                            <span className="n">05</span>Follow the law and AWS's rules
                        </h2>
                        <ul>
                            <li>Follow the anti-spam laws that apply where you are and where your recipients are.</li>
                            <li>
                                Follow the <a href="https://aws.amazon.com/aup/">AWS Acceptable Use Policy</a>, since
                                your email is sent through your own AWS account.
                            </li>
                        </ul>
                    </section>
                    <section className="legal-sec" id="sec-abuse">
                        <h2>
                            <span className="n">06</span>What we do about abuse
                        </h2>
                        <p>
                            If we see or are told about sending that breaks this policy, we may pause sending from a
                            workspace or suspend it. Where we can, we'll tell you first and help you fix the problem.
                        </p>
                    </section>
                    <section className="legal-sec" id="sec-report">
                        <h2>
                            <span className="n">07</span>Report abuse
                        </h2>
                        <p>
                            Received email sent through Sesame that you didn't ask for, or that looks harmful? Tell us
                            at <a href="mailto:contact@sesamemail.app">contact@sesamemail.app</a> and include the full
                            message with its headers if you can.
                        </p>
                    </section>
                </div>
            </main>
        </SiteLayout>
    );
}
