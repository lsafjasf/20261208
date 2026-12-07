.PHONY: test drill status

test:
	go test ./...

drill:
	go run ./cmd/policyreview drill -dir artifacts

status:
	go run ./cmd/policyreview status -dir artifacts
