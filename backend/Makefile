.DEFAULT_GOAL := release
TARGETS := prepare check run test vet verify verify-cold verify-postgres verify-mongo race arch-static test-l1 gate-auto coord-check surface-check release release-amd64 release-arm64 release-host release-audit doccheck dev-postgres-up dev-postgres-down dev-mongo-up dev-mongo-down
.PHONY: $(TARGETS)
export GO

$(TARGETS):
	@./tools/go --task $@
