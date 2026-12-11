CHECK_TARGETS := tidy fmt-check lint vuln unit-test migrations-check build

CONFIG ?= config.yaml
TEST_CONFIG ?= config.test.yaml
MIGRATION_CONFIG ?= ../../scripts/migrations.yaml
ATLAS ?= atlas
YQ ?= $(if $(wildcard $(HOME)/go/bin/yq),$(HOME)/go/bin/yq,yq)
export ATLAS YQ MIGRATION_CONFIG

.PHONY: migrate migrate-up migrate-status migrate-hash migrations-check

migrate migrate-up:
	sh ../../scripts/migrate.sh apply "$(CONFIG)" "$(MIGRATION_CONFIG)"

migrate-status:
	sh ../../scripts/migrate.sh status "$(CONFIG)" "$(MIGRATION_CONFIG)"

migrate-hash:
	sh ../../scripts/migrate.sh hash "$(CONFIG)" "$(MIGRATION_CONFIG)"

migrations-check:
	sh ../../scripts/migrate.sh validate "$(CONFIG)" "$(MIGRATION_CONFIG)"
