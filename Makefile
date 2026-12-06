# MMU Spool Lights for Prusa Connect Local.
#
#   make core      fetches the Prusa Connect Local source tree into .core
#                  (Go SDK)
#   make test      Go vet and tests
#   make release   builds the extension into release/
#
# Needs: Go 1.26, git, sha256sum.

# The Prusa Connect Local release this is built and tested against.
CORE_REPO   ?= https://github.com/prusa3d/prusa-connect.git
CORE_COMMIT ?= v0.1.0-beta.3
# The commit that tag must point at. A tag can be moved; a checkout at any
# other commit is refused. Empty skips the check (for a hand-made .core).
CORE_SHA    ?= 8093c2177599e245d4ff8aac558e201fd8fa5dde

CORE := .core

.PHONY: core core-sdk test release clean

# The checkout is cloned once. A .core that is already there is used as it is.
$(CORE)/sdk/go.mod:
	@if [ ! -e $(CORE) ]; then \
		git -c advice.detachedHead=false clone -q --depth 1 --branch $(CORE_COMMIT) $(CORE_REPO) $(CORE); \
	fi
	@test -f $@ || { echo "$(CORE) is there but holds no sdk/go.mod"; exit 1; }

# Every target that uses .core checks it first.
core-sdk: $(CORE)/sdk/go.mod
	@if [ -n "$(CORE_SHA)" ]; then \
		got="$$(git -C $(CORE) rev-parse HEAD 2>/dev/null)"; \
		if [ "$$got" != "$(CORE_SHA)" ]; then \
			echo "$(CORE) is at '$$got', expected $(CORE_COMMIT) = $(CORE_SHA)"; exit 1; \
		fi; \
	fi

core: core-sdk

test: core-sdk
	go vet ./... && go test -count=1 ./...

release: core-sdk
	sh scripts/pack.sh

clean:
	rm -rf release
