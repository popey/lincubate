default:
    @just --list

build:
    go build -o lb ./cmd/lb/

test:
    go test ./...

release:
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o lb-linux-amd64 ./cmd/lb/
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o lb-linux-arm64 ./cmd/lb/

clean:
    rm -f lb lb-linux-amd64 lb-linux-arm64
