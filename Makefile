VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build linux test check page serve-page docs pictures demo
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/idelia ./cmd/idelia

linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/idelia-linux-amd64 ./cmd/idelia

test:
	go test -race -count=1 ./...

check: test
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...

# idelia in the browser: make serve-page, then open the address it prints.
page:
	rm -rf web/dist && mkdir -p web/dist
	cp -r web/index.html web/page.js web/pictures.js web/page.css web/vendor web/dist/
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" web/dist/
	GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o web/dist/idelia.wasm ./cmd/idelia-page
	gzip -9 -k web/dist/idelia.wasm

serve-page: page
	go run ./web/serve

# idelia with an invented library, without a music server.
demo:
	go run ./tools/demo

# The documentation: make docs, then open the address it prints. It needs Ruby and Bundler.
docs:
	.github/mermaid.sh
	cd docs && bundle install && bundle exec jekyll serve --baseurl /docs

# Draws the pictures of idelia in the docs again, after a change that is seen in them.
pictures:
	IDELIA_PICTURES=write go test -count=1 -run 'TestPictures$$' ./internal/app
