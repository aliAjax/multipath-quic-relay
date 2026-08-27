APP=bin/relay
.PHONY: all fmt test race vet build run smoke clean
all: fmt test vet build
fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')
test:
	go test ./...
race:
	go test -race ./...
vet:
	go vet ./...
build:
	go build -o $(APP) ./cmd/relay
run:
	go run ./cmd/relay
smoke:
	./scripts/smoke.sh
clean:
	rm -rf bin
