# Reproducible local development and release-validation commands.

check: fmt-check vet race build

fmt:
    gofmt -w $(find . -name '*.go' -type f)

fmt-check:
    test -z "$(gofmt -l $(find . -name '*.go' -type f))"

test:
    go test ./...

race:
    go test -race ./...

vet:
    go vet ./...

build:
    go build .

cross-build:
    tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT; for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do goos=${target%/*}; goarch=${target#*/}; CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -buildvcs=false -trimpath -o "$tmp/troupe_${goos}_${goarch}" .; done

smoke:
    go run . --config troupe.json

release-check version="v1.0.0-test":
    ./scripts/release-build.sh '{{version}}'
