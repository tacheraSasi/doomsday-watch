.PHONY: run once test build vet fmt

run:
	go run .

once:
	go run . -once

test:
	go test ./...

build:
	go build -o avengers-doomsday-watch .

vet:
	go vet ./...

fmt:
	gofmt -w .
