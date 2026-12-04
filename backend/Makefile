.DEFAULT_GOAL := release
TASK_VERSION := v3.54.0
INSTALLER_REV := b5aef1c287a9be8038347a17646bdf4bc7185bce
TASK := .cache/tools/task-$(TASK_VERSION)/task
TARGETS := prepare check run test vet verify race arch-static test-l1 gate-auto coord-check surface-check release release-amd64 release-arm64 release-host release-audit doccheck
.PHONY: $(TARGETS)
export GO

ifeq ($(OS),Windows_NT)
# Native Windows Make does not require a POSIX shell.
$(TARGETS):
	@powershell.exe -NoProfile -ExecutionPolicy Bypass -File tools/go.ps1 --task $@
else
$(TARGETS): $(TASK)
	@mkdir -p .cache/tmp
	@TMPDIR="$(CURDIR)/.cache/tmp" "$(TASK)" --temp-dir .cache/task $@

# The upstream installer checks the archive against the release's SHA-256 manifest.
$(TASK):
	@mkdir -p "$(@D)" .cache/tmp
	@set -eu; export TMPDIR="$(CURDIR)/.cache/tmp"; \
	stage=$$(mktemp -d "$$TMPDIR/task.XXXXXX"); \
	trap 'rm -f "$$stage/install.sh" "$$stage/task"; rmdir "$$stage"' EXIT; \
	curl -fsSL "https://raw.githubusercontent.com/go-task/task/$(INSTALLER_REV)/install-task.sh" -o "$$stage/install.sh"; \
	sh "$$stage/install.sh" -b "$$stage" "$(TASK_VERSION)"; \
	mv -f "$$stage/task" "$@"
endif
