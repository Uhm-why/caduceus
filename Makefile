.PHONY: all build test bench vet fmt fmt-check clean

all: fmt-check vet test build
build:
	CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o bin/caduceus ./cmd/caduceus
test:
	go test -v -race -count=1 ./...
bench:
	go test -bench=. -benchmem -run=^$$ ./...
vet:
	go vet ./...
fmt:
	gofmt -s -w .
fmt-check:
	test -z "$$(gofmt -s -l .)"
clean:
	rm -rf bin/
