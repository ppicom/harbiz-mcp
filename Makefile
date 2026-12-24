.PHONY: snapshots record test release
snapshots:
	UPDATE_SNAPSHOTS=1 go test -count=1 -run '^TestStdio$$' ./cmd/harbiz-mcp
test:
	go test -count=1 ./...
release:
	sh scripts/build.sh
record:
	go run ./internal/record

.PHONY: check scan
check:
	@test -z "$$(gofmt -l cmd internal)" || { echo "Run gofmt on cmd and internal"; exit 1; }
	go mod verify
	GOPROXY=off go vet ./...
	GOPROXY=off go build ./...
	GOPROXY=off go test -count=1 -race ./...
	bash scripts/test-dependencies.sh
	bash release/test-publish.sh

scan:
	GOBIN="$(CURDIR)/.build/tools" go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
	@set -e; for os in darwin linux windows; do for arch in amd64 arm64; do \
		echo "Scanning $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch .build/tools/govulncheck ./...; \
	done; done

RELEASE_TOOLS := mise exec go@$(shell cat .go-version) github:orhun/git-cliff@2.14.2 github:goreleaser/goreleaser@2.20.6 --

.PHONY: release-preview release-test
release-test:
	$(RELEASE_TOOLS) bash release/test-policy.sh

release-preview: release-test
	$(RELEASE_TOOLS) bash release/preview.sh
