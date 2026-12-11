include ../../scripts/go.mk ../../scripts/database.mk

.PHONY: generate build run integration-test e2e-test test-all

generate:
	go generate -v ./ent ./internal/models/dbifc/... ./internal/models/coreifc/...

build:
	go build -o bin/reservation -v ./cmd/reservation

run:
	go run ./cmd/reservation --config "$(CONFIG)"

integration-test:
	mkdir -p bin
	$(MAKE) migrate CONFIG="$(TEST_CONFIG)"
	TEST_CONFIG="$(abspath $(TEST_CONFIG))" $(GOTESTSUM) --junitfile bin/integration.xml $(TEST_REPORT_ARGS) -- -tags=integration -count=1 -race -timeout 2m ./tests/integration/...

e2e-test:
	mkdir -p bin
	RESERVATION_PROJECT_ROOT="$(abspath ../..)" $(GOTESTSUM) --junitfile bin/e2e.xml $(TEST_REPORT_ARGS) -- -tags=e2e -count=1 -timeout 10m ./tests/e2e/...

test-all: unit-test integration-test
