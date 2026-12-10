# Security Policy

## Reporting a Vulnerability

Please report vulnerabilities privately through GitHub:
**[Report a vulnerability](https://github.com/getfider/fider/security/advisories/new)**
(Security tab → "Report a vulnerability").

This is our preferred channel. It keeps the report, discussion, fix and advisory in one place.
If you cannot use GitHub, email **contact@fider.io**. Email reports may be asked to refile through GitHub.

Please do not open public issues, pull requests or discussions for security problems.

## What a Report Must Include

Reports missing these will be closed without further investigation:

- **The affected version.** Only the [latest release](https://github.com/getfider/fider/releases/latest) is supported. Please confirm the issue reproduces there.
- **A working proof of concept.** Exact steps, HTTP requests and responses, or a script we can run against a local Fider instance.
- **The impact.** What an attacker gains, and which role they need (see the threat model below).
- **One issue per report.**

### Use of automated tools and AI

Reports produced with scanners or AI tools are welcome if a human has verified them.
Please tell us if a tool or AI generated the finding, and confirm you reproduced it yourself.
Unverified, speculative or generated reports will be closed without a detailed reply.

## Threat Model

Fider is multi-tenant. Each site (tenant) is isolated from every other tenant.

| Role | Trust |
| --- | --- |
| Anonymous visitor | Untrusted |
| Signed-in user | Untrusted |
| Collaborator | Partly trusted: moderates content, manages post statuses |
| Administrator | Trusted within their own tenant |

We are most interested in:

- Access to another tenant's data or settings
- Privilege escalation (for example, a user acting as a collaborator or admin)
- Account takeover, authentication or session bypass
- Stored or reflected XSS reachable by an untrusted user
- SQL injection, SSRF, path traversal, remote code execution
- Exposure of private data, such as email addresses, to users who should not see it

## Out of Scope

These are not treated as vulnerabilities unless the report shows a concrete, realistic impact:

- Anything that requires administrator access to your own tenant. Administrators are trusted by design. For example, they can add custom CSS, configure OAuth providers and manage users.
- Behaviour of custom OAuth / OpenID providers configured by an administrator
- Missing or weak security headers (CSP, HSTS, X-Frame-Options and similar) without a working exploit
- Clickjacking on pages with no sensitive actions
- CSRF on sign-in or sign-out
- Self-XSS, or attacks that require the victim to paste code into their own browser
- User or email enumeration
- Missing rate limiting, brute force, denial of service or volumetric attacks
- Version or software disclosure, verbose error messages, stack traces
- Email configuration (SPF, DKIM, DMARC)
- Outdated dependencies without a proven, reachable exploit in Fider
- Issues that need physical access, a compromised device or a malicious browser extension
- Social engineering or phishing
- Findings from automated scanners without a working proof of concept

## Response

We aim to acknowledge valid reports within 4 days.
Confirmed issues are fixed in a release, and we publish a GitHub Security Advisory with a CVE where appropriate.
Reporters are credited in the advisory unless they ask not to be.

## No Bug Bounty

Fider does not offer monetary rewards for vulnerability reports.
