.PHONY: parser test clean

all: generate vet hc nakatsugi test

hc: ./cmd/hc
	go build -C ./cmd/hc

nakatsugi: vet ./cmd/nakatsugi
	go build -C ./cmd/nakatsugi

clean:
	rm -f ./cmd/hc/hc ./cmd/nakatsugi/nakatsugi

generate:
	go generate ./internal/...

vet:
	go vet ./internal/config \
		./internal/health \
		./internal/ipc \
		./internal/core \
		./cmd/hc \
		./cmd/nakatsugi

test: generate hc nakatsugi
	go test ./internal/config \
		./internal/parser \
		./internal/health \
		./internal/ipc \
		./internal/core \
		./cmd/hc \
		./cmd/nakatsugi
