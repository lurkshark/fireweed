.PHONY: build test check release-snapshot

# Fixture subprocesses need a stable identity and bytewise filename ordering.
test check: export GIT_AUTHOR_NAME := Fireweed Test
test check: export GIT_AUTHOR_EMAIL := fixture@example.invalid
test check: export GIT_COMMITTER_NAME := Fireweed Test
test check: export GIT_COMMITTER_EMAIL := fixture@example.invalid
test check: export LC_ALL := C

build:
	go build -o bin/fireweed .

test:
	go test ./...

# Divide race tests by the first spec ID. The complementary filter also
# runs tests without a spec ID. Limit competing Git-heavy fixture suites.
even_specs := ^Test_[A-Z]+_[0-9][0-9][02468]_

# Some fixtures launch the race-instrumented test binary as a helper.
# Avoid the race detector's one-second exit delay on every such invocation.
check: export GORACE := $(GORACE) atexit_sleep_ms=0
check:
	go test -race -p 2 -run '$(even_specs)' ./...
	go test -race -p 2 -skip '$(even_specs)' ./...
	go vet ./...

# Builds all four archives and the tap formula without tokens or publication.
release-snapshot:
	goreleaser check
	goreleaser release --snapshot --clean
	python3 scripts/homebrew.py dist > dist/fireweed.rb
