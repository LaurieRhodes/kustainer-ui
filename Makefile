.PHONY: build run clean test test-go test-js dev vet deps

# Build the server binary
build:
	go build -o bin/server cmd/server/main.go

# Run the server
run: build
	./bin/server

# Run with hot reload (requires air: go install github.com/cosmtrek/air@latest)
dev:
	air

# Run all tests (Go + JS)
test: test-go test-js

# Run Go tests
test-go:
	go test -v ./...

# Run JS tests (KQL query builder — requires Node 18+)
test-js:
	node --test web/static/js/security-graph/__tests__/query-builder.test.js

# Run go vet
vet:
	go vet ./...

# Clean build artifacts
clean:
	rm -rf bin/ tmp/
	rm -f kustainer-ui server

# Download dependencies
deps:
	go mod download
	go mod verify
