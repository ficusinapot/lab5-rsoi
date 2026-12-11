include ../../scripts/go.mk ../../scripts/database.mk

.PHONY: generate build run integration-test test-all

generate:
	go generate -v ./ent ./internal/core/usecases/... ./internal/rest/...

build:
	go build -o bin/loyalty -v ./cmd/loyalty

run:
	go run ./cmd/loyalty --config "$(CONFIG)"

integration-test:
	mkdir -p bin
	sh ../../scripts/integration-test.sh "$(TEST_CONFIG)" $(GOTESTSUM) --junitfile bin/integration.xml $(TEST_REPORT_ARGS) -- -tags=integration -count=1 -race -timeout 3m ./tests/integration/...

test-all: unit-test integration-test
