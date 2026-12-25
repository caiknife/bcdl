.PHONY: build test vet check

build:
	mkdir -p ./out
	go build -ldflags="-s -w" -o ./out/bcdl ./bcdl

test:
	go test ./...

vet:
	go vet ./...

check: test vet
