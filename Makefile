# Local entry points for the kos-settings extension package. CI runs `lint`,
# `unit`, `coverage` and `integration`, one step per target; nothing here pushes
# or publishes.
SHELL := /bin/sh
GO ?= go
JS ?= node

.PHONY: all lint fmt-check vet js-check unit integration coverage test pack clean

all: lint test

# fmt-check fails on any file gofmt would rewrite, so a stale format cannot hide
# behind a passing test run.
fmt-check:
	@unformatted=$$(gofmt -l $$(git ls-files '*.go')); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt required for:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	$(GO) vet ./...

# js-check parses every browser module; a syntax error is caught here rather
# than in the panel that loads it.
js-check:
	@for file in $$(git ls-files '*.js'); do $(JS) --check "$$file" || exit 1; done

# unit runs the migrated unit tests: the Go packages that ship production code
# and the browser modules under tests/unit.
unit:
	$(GO) test ./pkg/... ./cmd/... -count=1
	@files=$$(git ls-files --cached --others --exclude-standard -- ':(glob)tests/unit/**/*.test.js'); $(JS) --test $$files

# integration keeps the contract evidence that needs the page shell or the
# install gate; it is deliberately not part of the coverage denominator.
integration:
	$(GO) test ./tests/integration/... -count=1 -v

# coverage is the one gate: raw Go statement counts and Node line counts, with
# the Node source-completeness guard. GO_RUN and NODE_NAME_PATTERN select a real
# subset of tests without changing the denominator.
coverage:
	@status=0; \
	COVERAGE_MIN=$(COVERAGE_MIN) GO_RUN='$(GO_RUN)' GO=$(GO) bash hack/coverage.sh go || status=1; \
	COVERAGE_MIN=$(COVERAGE_MIN) NODE_NAME_PATTERN='$(NODE_NAME_PATTERN)' JS=$(JS) bash hack/coverage.sh node || status=1; \
	exit $$status

lint: fmt-check vet js-check

test: unit

pack:
	$(GO) run ./cmd/kos-settings-pack -out dist/kos-settings.tar

COVERAGE_MIN ?= 80
GO_RUN ?= .
NODE_NAME_PATTERN ?=

clean:
	$(GO) clean -testcache
	rm -rf dist
