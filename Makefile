.PHONY: fmt vet test race build demo clean

GO ?= go

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test -count=1 ./...

race:
	$(GO) test -race -count=1 ./...

build:
	mkdir -p bin
	$(GO) build -o bin/decisionchain ./cmd/decisionchain

demo:
	bash scripts/demo.sh

clean:
	rm -rf bin artifacts/decisionchain
