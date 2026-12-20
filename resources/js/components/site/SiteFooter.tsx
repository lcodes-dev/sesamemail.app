import { Link } from '@inertiajs/react';

import { githubUrl } from '@/components/site/GitHub';
import Wordmark from '@/components/site/Wordmark';

export default function SiteFooter() {
    return (
        <footer id="site-footer">
            <div className="wrap">
                <div className="foot-top">
                    <div>
                        <Wordmark />
                        <p className="foot-tag">
                            Open-source transactional email, a shared inbox and campaigns, on your own Amazon SES.
                        </p>
                    </div>
                    <div className="foot-col">
                        <h4>Product</h4>
                        <ul>
                            <li>
                                <Link href="/send">Send</Link>
                            </li>
                            <li>
                                <Link href="/inbox">Inbox</Link>
                            </li>
                            <li>
                                <Link href="/marketing">Marketing</Link>
                            </li>
                            <li>
                                <Link href="/pricing">Pricing</Link>
                            </li>
                        </ul>
                    </div>
                    <div className="foot-col">
                        <h4>Build</h4>
                        <ul>
                            <li>
                                <Link href="/aws">Bring your own AWS</Link>
                            </li>
                            <li>
                                <Link href="/developers">Developers</Link>
                            </li>
                            <li>
                                <Link href="/docs/api">Docs</Link>
                            </li>
                            <li>
                                <Link href="/self-hosting">Self-hosting</Link>
                            </li>
                            <li>
                                <a href={githubUrl}>GitHub</a>
                            </li>
                        </ul>
                    </div>
                    <div className="foot-col">
                        <h4>Legal</h4>
                        <ul>
                            <li>
                                <Link href="/terms">Terms</Link>
                            </li>
                            <li>
                                <Link href="/privacy">Privacy</Link>
                            </li>
                        </ul>
                    </div>
                </div>
                <div className="foot-bottom">
                    <span>© {new Date().getFullYear()} Sesame Mail</span>
                </div>
            </div>
        </footer>
    );
}
