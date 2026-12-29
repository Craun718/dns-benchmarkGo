# dns-benchmarkGo

A testing tool for evaluating the accessibility and performance of DNS servers worldwide on your local machine.

[English](./README.en.md) | [中文](./README.md)

Written in Golang with support for Windows, macOS, and Linux.

The CLI and GUI are separate programs. The CLI runs terminal benchmarks and can launch the companion GUI to display analysis results. The desktop interface supports configuration, live progress, cancellation, and result analysis.

**You must disable TUN mode and virtual network card mode in all proxy software, otherwise it will affect the test results.**

> If multiple servers show test latency less than 5ms, please check if network services are being hijacked by your local ISP.

## Data Analysis Dashboard Preview

![Data Analysis Dashboard Preview](https://github.com/user-attachments/assets/c743f7ba-4d77-4d16-8515-02c0dc99ddfa)

[Data Analysis Dashboard with Sample Data](https://bench.dash.2020818.xyz)

## Usage

![CLI Preview](./images/cli-preview.jpg)

Download the CLI or GUI asset for your system and architecture. CLI filenames start with `dns-benchmarkGo-cli-`, and GUI filenames start with `dns-benchmarkGo-gui-`. [Releases](https://github.com/NtskwK/dns-benchmarkGo/releases)

| System | GUI launch and requirements |
| --- | --- |
| Windows | Double-click the GUI `.exe`. Run the CLI `.exe` from a terminal. |
| macOS | Download the GUI executable for your architecture. Use `chmod +x` before the first run, then launch it from a terminal, for example `./dns-benchmarkGo-gui-macos-arm64`. Requires macOS 13 or later. |
| Linux | Install the GUI package with `sudo apt install ./<gui-package>.deb`, then open **DNS Benchmark** from the applications menu. The GUI requires GTK 4.14+. The CLI can run independently on headless Linux. |

After running `make build` on macOS, run the appropriate `release/dns-benchmarkGo-gui-macos-*` executable from a terminal to open the GUI. Run the corresponding `release/dns-benchmarkGo-cli-macos-*` executable to use the CLI. The examples below use `dns-benchmarkGo` as the CLI command name.

Import and save JSON from the GUI, or pass a result path as the only argument to the GUI executable. For example, on Windows amd64 run `.\dns-benchmarkGo-gui-windows-amd64.exe "results.json"`, and on Apple silicon Mac run `./dns-benchmarkGo-gui-macos-arm64 "results.json"`.

By default, the program runs in fixed domain count mode: it tests up to 20 servers at a time, querying the same 100 domains per server with 10 concurrent queries (unresponsive servers fail fast after probing). Use `-n` to adjust domains per server, `-t` to switch to fixed-duration stress testing (seconds per server), `-w` to adjust the number of servers in parallel, and `-c` to adjust per-server concurrency.

After testing is complete, results will be output to a JSON file in the current directory with a name like `dnspy_result_2024-11-07-17-32-13.json`.

Enter `Y` or press Enter after a benchmark to open its dashboard. Run `dns-benchmarkGo results.json` to analyze an existing result. The CLI looks for the GUI beside itself or on PATH. If the GUI is missing, fails to start, or takes more than 30 seconds to become ready, the CLI serves the dashboard at `http://127.0.0.1:8007` and tries to open your browser. Enter `n` to exit after saving the CLI result.

### Benchmark result changes

Query sampling is now fixed at 100%, and latency supports fractional milliseconds. Existing JSON files still open in the dashboard. To compare QPS or rankings across runs, rerun them with the same version and parameters.

### Running from Source Code

#### 1. Clone this repository and initialize submodules

```bash
git clone --recurse-submodules https://github.com/NtskwK/dns-benchmarkGo.git
cd dns-benchmarkGo
```

If you've already cloned the repository, you can initialize submodules with:

```bash
git submodule update --init --recursive
```

#### 2. Run the native desktop app

Install Go 1.27.3, then run this from the repository root:

```bash
go run -tags mygo_nowebview ./cmd/dns-benchmarkGo-gui
```

You can also run `make run-gui`. The desktop app uses MyGo UI and builds with Go alone. The CLI's browser analysis page still requires Node.js and the pnpm version declared in `web/package.json`. Once installed, run `make run` from the repository root to build the browser analysis page and start the CLI.

## Available Parameters

```batch
$dns-benchmarkGo --help

Parameter Description:
  -c, --concurrency int   Concurrency for each test
                           (default 10)
  -n, --count int         Number of domains to test per server (default mode, mutually exclusive with --duration)
                           (default 100)
  -d, --domains string    File path for storing domain data to batch test
                          File format: one entry per line
                          If not modified, uses built-in 10,000 popular domains
                           (default "@sampleDomains@")
  -t, --duration int      Duration for each server in seconds (switches to fixed-duration mode when set)
  -f, --file string       File path for storing server data to batch test
                          Must be a file path relative to the current program working directory
                          File format: one entry per line

  -g, --geo string        Independent feature: Use GeoIP database for IP or domain geolocation query

      --json              Output logs in JSON format

  -l, --level string      Log level
                          Options: debug,info,warn,error,fatal,panic
                           (default "info")
      --no-aaaa           Do not resolve AAAA records for each test

  -o, --output string     Output file path for results
                          Must be a file path relative to the current program working directory
                          If not specified, outputs to dnspy_result_<current_time>.json in current working directory

      --prefer-ipv4       Prefer IPv4 addresses when converting DNS server domain names to IP addresses
                           (default true)
  -s, --server strings    Manually specify servers to test, supports multiple

  -w, --worker int        How many DNS servers to test simultaneously
                           (default 20)
```

## Building

Build Requirements:

- Install Go 1.27.3, Node.js, the pnpm version declared in `web/package.json`, and `make`. The optional geolocation data update uses `curl`.

- Ability to access Github to download resource files

- If you encounter the following issue on Windows, please use `gitbash` to execute the commands.

> 'GOOS' is not recognized as an internal or external command,
operable program or batch file.

### Build Process

#### 1. Clone this repository and initialize submodules

```bash
# Clone this repository (including submodules)
git clone --recurse-submodules https://github.com/NtskwK/dns-benchmarkGo.git
cd dns-benchmarkGo
```

If you've already cloned the repository, you can initialize submodules with:

```bash
git submodule update --init --recursive
```

#### 2. Update data files (optional)

```bash
# Update all
make update 
# Update geodata
make update-geodata 
# Update dnspyre submodule
make update-dnspyre
```

#### 3. Build

```bash
make build
```

The Windows manifest objects are linked by `go build`. Regenerate them after editing the manifest with `go generate -run go-winres ./cmd/dns-benchmarkGo-gui`. For release validation, publish a prerelease tag, verify the native launch, fallback, benchmark and file-dialog scenarios on the supported platforms, then dispatch the release workflow on the stable tag with desktop acceptance confirmed.

## Thanks

- [dns-benchmark](https://github.com/xxnuo/dns-benchmark)
- [dnspyre](https://github.com/Tantalor93/dnspyre)
