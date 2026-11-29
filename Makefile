# Everything CI runs on the tooling, for a clone. The apps themselves are
# checked with `make check`.

.PHONY: test check lint

test:
	cd tools/appctl && go vet ./... && go test -race -count=1 ./...
	sh scripts/test-changes.sh
	sh scripts/test-app-version.sh
	sh scripts/test-package-app.sh

# app.yaml, catalog.yaml, README.md, CHANGELOG.md and decisions.md of every app.
check:
	$(if $(wildcard apps/*/),cd tools/appctl && go run . check $(addprefix ../../,$(wildcard apps/*/)),@echo "no app yet")
	cd tools/appctl && go run . check-yanked ../../yanked.txt
	sh scripts/check-app-list.sh

# Needs actionlint and shellcheck on the PATH.
lint:
	sh scripts/pin-actions.sh --check
	actionlint
	shellcheck -s sh scripts/*.sh
