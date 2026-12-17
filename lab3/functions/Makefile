FUNCTIONS := ingest processor history uploadurl

.PHONY: build test clean $(FUNCTIONS)

build: $(FUNCTIONS)

$(FUNCTIONS):
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags lambda.norpc -trimpath \
		-ldflags="-s -w" -o build/$@/bootstrap ./cmd/$@

test:
	go test ./...

clean:
	rm -rf build
