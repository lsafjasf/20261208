.PHONY: fmt vet test demo clean

GO ?= go

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./... -count=1

demo:
	$(GO) run ./cmd/defectreview demo -dir ./demo-data

clean:
	rm -rf ./data ./demo-data
