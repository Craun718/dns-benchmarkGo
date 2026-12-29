export GOTOOLCHAIN := go1.27.3

all: run

build-frontend:
	@echo building frontend...
	cd web && pnpm install --frozen-lockfile && pnpm build

build: build-frontend
	@echo building dnsbenchmark...
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags "-s -w" -tags release -o release/dns-benchmarkGo-darwin-amd64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -tags release -o release/dns-benchmarkGo-darwin-arm64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -tags release -o release/dns-benchmarkGo-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-s -w" -tags release -o release/dns-benchmarkGo-linux-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -tags release -o release/dns-benchmarkGo-windows-amd64.exe .
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -ldflags "-s -w" -tags release -o release/dns-benchmarkGo-windows-arm64.exe .

run: build-frontend
	go run .

update-geodata:
	@echo updating geolocation data...
	curl https://cdn.jsdelivr.net/gh/Loyalsoldier/geoip@release/Country.mmdb -o ./res/Country.mmdb

update-dnspyre:
	@echo updating dnspyre submodule...
	git submodule update --remote dnspyre

update: update-geodata update-dnspyre

.PHONY: all build-frontend build run clean update-geodata update-dnspyre update
