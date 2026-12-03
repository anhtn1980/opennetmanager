## Summary
<!-- One paragraph. For gate:G1/G2 add: decision needed, options, recommendation. -->

## Card
- Card id: <!-- CARD-M1-NN, link to the card file -->
- Issue: <!-- Closes #NN -->

## Gate
- [ ] G0 (CI + Reviewer)
- [ ] G1 (engineer approval; add the `gate:G1` label)
- [ ] G2 (owner only; add the `gate:G2` label)

## SEC items implemented or affected (SEC-088)
<!-- List SEC-NNN with one line each, or write "none" with a reason. Changes to auth,
     RBAC, sessions, vault/crypto, discovery scope or rate limits, plugin host or egress are G1. -->

## Test evidence
<!-- Commands that really ran and their results, with links to CI runs. Say what was not run. -->

## Risks and limitations

## Changelog fragment
<!-- Link: docs/change-management/unreleased/CARD-M1-NN.md -->

## Checklist
- [ ] Only the card's owned paths changed (`go.mod`/`go.sum`/`web/package*.json` only via tidy/install)
- [ ] `make check` passes
- [ ] No credentials, tokens or customer data; no device writes (disabled until M6)
