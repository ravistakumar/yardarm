# yardarm: build, test and check the kit and its example. Every Go command uses the local toolchain
# only, so it never downloads one. Go's own per-user build cache is used; inside a sandbox that cannot
# write it, set GOCACHE to a folder of your own (never a shared one such as /tmp/gocache).

GO  := GOTOOLCHAIN=local go
BIN := bin/cfgcheck

.PHONY: build test fmt fmt-check vet gen gen-check check demo demo-check links measure cobra vulncheck clean

# The example tool, built from this checkout.
build:
	$(GO) build -trimpath -o $(BIN) ./examples/cfgcheck

test:
	$(GO) test ./...

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "run make fmt; these files are not gofmt-clean:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

# The generated files (docs/codes.md and the example's codes page and skill) are checked by the tests
# named Golden. gen rewrites them from the source; gen-check fails when one is not current.
gen:
	YARDARM_UPDATE=1 $(GO) test -count=1 -run Golden ./...

gen-check:
	$(GO) test -count=1 -run Golden ./...

check: fmt-check vet test build gen-check

# Not part of check. demo runs the walkthrough in examples/demo in a temporary folder; demo-check
# fails when its output differs from examples/demo/transcript.txt, and CI runs it.
demo:
	bash examples/demo/run.sh

demo-check:
	sh scripts/demo-check.sh

links:
	sh scripts/links.sh

# measure runs the example's slip, limit, advice and catalog tests and prints only their summary
# lines, the ones that start "yardtest: ". When a test fails it prints the whole output instead and
# fails; it also fails when no summary line was printed, since a check that ran nothing proves nothing.
measure:
	@out=$$($(GO) test -count=1 -v -run 'Slip|Limit|Advice|Catalog' ./examples/... 2>&1); rc=$$?; \
	if [ $$rc -ne 0 ]; then printf '%s\n' "$$out"; echo "measure: the tests failed (exit $$rc); their output is above" >&2; exit 1; fi; \
	lines=$$(printf '%s\n' "$$out" | grep 'yardtest: ' | sed 's/^[[:space:]]*[^[:space:]]*\.go:[0-9][0-9]*: //'); \
	if [ -z "$$lines" ]; then echo "measure: the tests printed no yardtest summary line" >&2; exit 1; fi; \
	printf '%s\n' "$$lines"

# The Cobra example is a module of its own (examples/cobra), so the root module keeps to the standard
# library. Its first run downloads cobra and its dependencies, which the go.sum there checks, so it
# needs the network. The build writes to /dev/null: `go build ./...` on one main package would leave
# its program in the folder.
cobra:
	cd examples/cobra && $(GO) vet ./... && $(GO) test ./... && $(GO) build -o /dev/null ./...

# vulncheck downloads govulncheck, so it needs the network.
GOVULNCHECK_VERSION = v1.10.0

vulncheck:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...
	cd examples/cobra && $(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

clean:
	rm -rf bin
