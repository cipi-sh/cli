<!-- cipi-template: the same file is in every Cipi repository, kept in sync by the maintainers.
Thanks for contributing to cipi-cli. Please read CONTRIBUTING.md first.
Title: "<version or area>: what changes for the user" — e.g. "cipi disk: measure a few apps at a time".
No AI attribution in the title, the description or the commits (no "Generated with…", no Co-authored-by for a tool).
Security fixes: don't open a public pull request; use a private advisory.
-->

## What and why

<!-- What changes for the people who use it, and why it is needed. -->

Fixes #

## How it was tested

<!-- The commands you ran and their summary lines, e.g. "=== 15 passed, 0 failed ===".
     What you checked by hand, and where (Ubuntu 24.04 / 26.04, a throwaway server, the panel). -->

## What happens on update

<!-- Core: does a server that updates need a migration? What does it do?
     Packages: does anything change for existing users? Which Cipi / API version does it need? -->

## Checklist

- [ ] It does one thing, and it is linked to an issue (or it is a small fix).
- [ ] Tests cover it, and the existing tests still pass.
- [ ] Messages, help and docs are in plain English, in the project's voice.
- [ ] No secrets, tokens or personal data in the code, the tests or this description.
- [ ] The title and every commit follow CONTRIBUTING.md (`python3 .github/scripts/pr_policy.py range origin/main..HEAD`); no AI attribution anywhere.
- [ ] `CHANGELOG.md` has the entry, where the repository keeps one.
- [ ] `go vet ./...` and `go test ./...` pass; `gofmt` on the files I touched.
<!-- Maintainers add: the version, the ADR, the website, the board's Release. -->
