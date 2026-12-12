BINARY := bin/archer-opt

.PHONY: build build-all test test-cover vet clean status dry-run run watch

build:
	go build -o $(BINARY) ./cmd/archer-opt

build-all:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/archer-opt-darwin-arm64 ./cmd/archer-opt
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/archer-opt-darwin-amd64 ./cmd/archer-opt
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/archer-opt-linux-amd64 ./cmd/archer-opt
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/archer-opt-linux-arm64 ./cmd/archer-opt
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/archer-opt-windows-amd64.exe ./cmd/archer-opt

watch: build
	./$(BINARY) --watch

test:
	go test -v -race ./...

test-cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

vet:
	go vet ./...

status: build
	./$(BINARY) --status

dry-run: build
	./$(BINARY) --dry-run

run: build
	./$(BINARY)

clean:
	rm -rf bin coverage.out
