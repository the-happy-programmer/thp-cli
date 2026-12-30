# Security policy

## Reporting a vulnerability

Please don't open a public issue for a security problem. Report it privately through GitHub:
**Security → Report a vulnerability** on this repository
([direct link](https://github.com/the-happy-programmer/thp-cli/security/advisories/new)).

Include what you found, how to reproduce it, and the `thp --version` output. You'll get a reply
within a few days, and a fix or a plan before anything is made public.

## Supported versions

Only the latest release gets security fixes. Update with `brew upgrade thp`.

## What thp protects

- **The session token.** It's kept in the system keychain (macOS Keychain, Windows Credential
  Manager, Secret Service on Linux), or in `~/.config/thp/credentials` with permissions `0600`
  where there is none. It's never printed or logged.
- **Its reach.** The token only works on the site's `/api/cli/*` endpoints, not the rest of your
  account. Each account keeps at most 3 CLI sessions, and you can sign any of them out from
  Settings on thehappyprogrammer.com.
- **The device code.** The secret half of the login code stays in memory and is never printed.
  Only approve a code on the website if you ran `thp login` yourself just now.
