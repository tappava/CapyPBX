# For Linux/macOS. On Windows: .\build.ps1
VERSION ?= $(patsubst v%,%,$(shell git describe --tags --always --dirty 2>/dev/null || echo 1.0.0))
LDFLAGS := -s -w -X capypbx/internal/app.Version=$(VERSION)
export CGO_ENABLED=0

.PHONY: test build all run clean

test:
	go vet ./...
	go test ./...

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/capypbx ./cmd/capypbx

all:
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/capypbx.exe ./cmd/capypbx
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/capypbx-linux-amd64 ./cmd/capypbx
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/capypbx-linux-arm64 ./cmd/capypbx
	GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/capypbx-macos-arm64 ./cmd/capypbx

run: build
	./bin/capypbx -data ./data

clean:
	rm -rf bin
