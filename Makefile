# Everything CI runs on the tooling, for a clone. The apps themselves are
# checked with `make check`.

.PHONY: test check lint regulus-bin

test:
	cd tools/appctl && go vet ./... && go test -race -count=1 ./...
	sh scripts/test-changes.sh
	sh scripts/test-app-version.sh
	sh scripts/test-package-app.sh

# app.yaml, catalog.yaml, README.md, CHANGELOG.md and decisions.md of every app.
# The rules of app.yaml are the validator of Regulus (`regulus app check`):
# `make check` builds Regulus from GitHub (scripts/build-regulus.sh; set REGULUS
# to a built executable to skip that, or REGULUS_REF to another branch), and
# without it appctl says that the manifest rules were NOT checked.
REGULUS ?= $(CURDIR)/.regulus-bin/regulus

check:
	$(if $(wildcard apps/*/),$(MAKE) --no-print-directory regulus-bin && cd tools/appctl && go run . check -regulus $(REGULUS) $(addprefix ../../,$(wildcard apps/*/)),@echo "no app yet")
	cd tools/appctl && go run . check-yanked ../../yanked.txt
	sh scripts/check-app-list.sh

regulus-bin:
	@test -x $(REGULUS) || { mkdir -p $(dir $(REGULUS)) && sh scripts/build-regulus.sh $(REGULUS); }

# Needs actionlint and shellcheck on the PATH.
lint:
	sh scripts/pin-actions.sh --check
	actionlint
	shellcheck -s sh scripts/*.sh
