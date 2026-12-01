.PHONY: parser test clean

clean:
	rm -f ./cmd/hc/hc

generate:
	go generate ./internal/...

hc: ./cmd/hc
	go build -C ./cmd/hc

vet:
	go vet ./internal/config \
		./internal/health \
		./internal/ipc \
		./internal/core \
		./cmd/hc

test: hc
	go test ./internal/config \
		./internal/parser \
		./internal/health \
		./internal/ipc \
		./internal/core \
		./cmd/hc
