## Summary

<!-- What changed and why? -->
Closes #

## Verification

- [ ] `gofmt -l cmd internal` is clean
- [ ] `go vet ./...` passes
- [ ] `go test -race -cover ./...` passes
- [ ] `go build -trimpath -ldflags="-s -w" -o oxtan ./cmd/oxtan` succeeds
- [ ] Tests cover the change (no credentials or real hostnames included)
