CONFIG ?= chirp.yaml

.PHONY: test vet check run-server

vet:
	go vet ./...

test:
	go test -race ./...

# What must be green before a commit.
check: vet test

run-server:
	go run ./cmd/chirpd -config $(CONFIG)
