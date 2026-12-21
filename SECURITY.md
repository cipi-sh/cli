<!-- cipi-template: the same file is in every Cipi repository, kept in sync by the maintainers. -->

# Security policy

Thank you for helping keep cipi-cli and the servers that run it safe.

## Report a vulnerability privately

**Please do not open a public issue, pull request or discussion for a security problem.**

Use GitHub's private vulnerability reporting: [report a vulnerability in cipi-sh/cli](https://github.com/cipi-sh/cli/security/advisories/new). Only the maintainers can see the report, and we work on the fix with you there. If you are not sure which repository is affected, report it in [cipi-sh/cipi](https://github.com/cipi-sh/cipi/security/advisories/new): we route it.

A useful report has:

- what an attacker can do, and from where (the internet, an app on the same server, a panel user…);
- the steps to reproduce, with the versions: `sudo cipi version` on the server, and the version of cipi-cli;
- a proof of concept, if you have one;
- how you would like to be credited.

Test only on servers you own or are allowed to test.

## What happens next

- We acknowledge the report and tell you who is looking at it.
- We reproduce it on a throwaway server, fix it in private, and ask you whether the fix closes it.
- We release the fix, then publish the advisory and credit you, unless you prefer to stay anonymous.
- Please keep the details private until the advisory is published. If you need a disclosure date, tell us and we agree one.

## Supported versions

Fixes go into the latest release. Cipi servers install the core's fixes on their own at night (`cipi self-update`); the panel and the API update themselves too.

## Out of scope

- Vulnerabilities in third-party software (PHP, nginx, MariaDB, Ubuntu, WordPress…): report them upstream. If Cipi's defaults make one worse, that is in scope.
- The configuration of a particular server (a weak password, a firewall turned off).
- The code of the apps a server hosts.
