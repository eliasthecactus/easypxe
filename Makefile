VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)
ARCHES := amd64 arm64

.PHONY: all assets web build test docker dist clean

all: build

assets: ## download the pinned iPXE + wimboot binaries
	./scripts/fetch-assets.sh

web: ## build the web UI into web/dist
	cd web && npm ci --no-audit --no-fund && npm run build && touch dist/.gitkeep

build: ## build bin/easypxe for this machine (run "make assets web" once first)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/easypxe ./cmd/easypxe

test:
	go vet ./... && go test ./...

docker:
	docker build --build-arg VERSION=$(VERSION) -t easypxe:$(VERSION) .

dist: ## release files in dist/: Linux tarballs, SHA256SUMS, install.sh
	rm -rf dist && mkdir -p dist
	for arch in $(ARCHES); do \
		mkdir -p dist/tmp-$$arch && \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o dist/tmp-$$arch/easypxe ./cmd/easypxe && \
		cp LICENSE THIRD_PARTY.md README.md dist/tmp-$$arch/ && \
		tar -C dist/tmp-$$arch -czf dist/easypxe_linux_$$arch.tar.gz easypxe LICENSE THIRD_PARTY.md README.md && \
		rm -rf dist/tmp-$$arch || exit 1; \
	done
	cp install.sh dist/install.sh
	cd dist && (command -v sha256sum >/dev/null && sha256sum *.tar.gz install.sh || shasum -a 256 *.tar.gz install.sh) > SHA256SUMS

clean:
	rm -rf bin dist
