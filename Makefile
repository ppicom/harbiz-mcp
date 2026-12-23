.PHONY: snapshots record test release
snapshots:
	UPDATE_SNAPSHOTS=1 go test -count=1 -run '^TestStdio$$' ./cmd/harbiz-mcp
test:
	go test -count=1 ./...
release:
	sh scripts/build.sh
record:
	go run ./internal/record
