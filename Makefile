.PHONY: fmt vet test race demo build

fmt:
	gofmt -w cmd internal

vet:
	go vet ./...

test:
	go test ./...

race:
	go test -race ./...

build:
	go build -o bin/batchimport ./cmd/batchimport

demo:
	bash scripts/demo.sh
