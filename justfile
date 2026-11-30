lint:
    golangci-lint run ./...

test:
    go test ./...

fuzz time="10m":
    go test -run '^$' -fuzz FuzzParse -fuzztime {{time}} .

ready: lint test
