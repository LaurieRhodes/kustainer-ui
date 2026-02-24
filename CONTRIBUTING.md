# Contributing to Kustainer UI

Thank you for your interest in contributing.  This document covers how to get involved.


## Getting Started

1. Fork the repository
2. Clone your fork and set up the development environment — see [docs/engineering/development.md](docs/engineering/development.md)
3. Create a feature branch from `main`


## Development Workflow

```bash
# Build
make build

# Run in development mode (live template reload)
make dev

# Run all tests
make test

# Check for issues
make vet
```


## What to Contribute

**Good first contributions:**
- Adding tests to untested packages (`internal/api`, `internal/kusto`, `internal/importer`)
- Improving error messages and logging
- Documentation fixes and improvements
- KQL schema definitions for additional Azure log types

**Larger contributions:**
- New connection types for additional Azure services
- Platform plugins (AWS, GCP) — see [docs/engineering/PLUGIN_ARCHITECTURE.md](docs/engineering/PLUGIN_ARCHITECTURE.md)
- Detection rules with MITRE ATT&CK mapping
- Report templates


## Code Style

- Go: standard `gofmt` formatting, `go vet` clean
- Exported types and functions should have godoc comments
- Use `log.Printf` for operational logging (not `fmt.Printf`)
- JavaScript: vanilla ES modules, no build tooling required
- Use `debug.log()` for development logging — do not commit direct `console.log` calls


## Pull Request Process

1. Ensure `go vet ./...` and `go test ./...` pass
2. Ensure `go build ./...` succeeds
3. Keep commits focused — one logical change per commit
4. Update documentation if behaviour changes
5. Describe what the PR does and why in the PR description


## Reporting Issues

Use GitHub Issues.  For security vulnerabilities, see [SECURITY.md](SECURITY.md).


## License

By contributing, you agree that your contributions will be licensed under the MIT License.
