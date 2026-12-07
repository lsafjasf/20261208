.PHONY: test race demo build

test:
	go test ./...

race:
	go test -race ./...

demo:
	bash scripts/demo.sh

build:
	go build ./cmd/archive
