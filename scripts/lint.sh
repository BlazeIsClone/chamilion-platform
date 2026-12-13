#!/usr/bin/env bash
# Static checks, identical locally and in CI: gofmt, go vet, golangci-lint, sqlc drift.
source "$(dirname "$0")/lib.sh"

GOLANGCI_LINT_VERSION=v2.1.6

echo "==> gofmt"
unformatted="$(gofmt -l cmd internal migrations)"
[[ -z "$unformatted" ]] || die "files need gofmt:"$'\n'"$unformatted"

echo "==> go vet"
go vet ./...

echo "==> golangci-lint"
go run "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}" run ./...

echo "==> sqlc diff"
go tool sqlc diff || die "generated sqlc code is stale: run 'make sqlc'"
