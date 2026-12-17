# Runbook smoke test (owned by CARD-M1-47; SPEC-004 SEC-014, SEC-066; SPEC-001
# §5). Runs the backup and restore procedure of docs/runbooks/BACKUP_RESTORE.md
# against a throw-away Compose stack. Needs Docker with Compose, the image from
# "make image", openssl, gpg, curl and jq; not part of "make build" or "make check".
#
#   make image runbook-smoke

.PHONY: runbook-smoke

runbook-smoke:
	sh deploy/test/restore-smoke.sh
