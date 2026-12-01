# Security policy

During pre-1.0 development, maintainers review security reports for the latest `0.0.x` release and `main`. Earlier patch releases do not have separate maintenance branches.

## Report privately

Open a [private GitHub Security Advisory](https://github.com/masterkeysrd/kite/security/advisories/new) rather than a public issue. Include the Kite version or commit, terminal and OS, the behavior you observed, and its impact. Omit credentials, clipboard contents, and other private data.

We aim to acknowledge reports within seven days. Maintainers will follow up in the advisory to confirm the affected versions, agree on next steps, and coordinate disclosure when a fix is available.

## Areas of interest

- **Terminal output:** Tell us if text supplied as content is interpreted as a terminal command rather than displayed as text.
- **Clipboard:** The default provider uses terminal OSC 52 for plain text. The optional `extras/clipboard` provider accesses the local OS clipboard and supports multiple formats. Identify which provider was active.
- **DevTools:** The inspector is intended for local development and binds to loopback by default. Keep it on loopback; note any explicit bind address when reporting unexpected access.
