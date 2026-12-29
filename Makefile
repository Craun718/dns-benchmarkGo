export GOTOOLCHAIN := go1.27.3

all: run

build-frontend:
	@echo building frontend...
	cd web && pnpm install --frozen-lockfile && pnpm build

build: build-frontend
	@echo building dnsbenchmark...
	bash packaging/build.sh macos amd64 release
	bash packaging/build.sh macos arm64 release
	bash packaging/build.sh linux amd64 release
	bash packaging/build.sh linux arm64 release
	bash packaging/build.sh windows amd64 release
	bash packaging/build.sh windows arm64 release

run: build-frontend
	go run ./cmd/dns-benchmarkGo

run-gui:
	go run -tags mygo_nowebview ./cmd/dns-benchmarkGo-gui

update-geodata:
	@echo updating geolocation data...
	curl https://cdn.jsdelivr.net/gh/Loyalsoldier/geoip@release/Country.mmdb -o ./res/Country.mmdb

update-dnspyre:
	@echo updating dnspyre submodule...
	git submodule update --remote dnspyre

update: update-geodata update-dnspyre

.PHONY: all build-frontend build run run-gui clean update-geodata update-dnspyre update
