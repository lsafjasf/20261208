.PHONY: fmt vet test race build demo

fmt:
	gofmt -w *.go cmd

vet:
	go vet ./...

test:
	go test ./...

race:
	go test -race -count=1 ./...

build:
	go build -o bin/coursecover ./cmd/coursecover

demo:
	bash scripts/demo.sh
