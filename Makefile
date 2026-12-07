.PHONY: fmt vet test demo clean

GO ?= go

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./... -count=1 -v

demo:
	$(GO) run ./cmd/handover demo -store ./handover-demo-data

clean:
	rm -rf ./handover-data ./handover-demo-data
