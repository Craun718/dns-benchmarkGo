# dns-benchmarkGo

一款用于本地测试全世界的 DNS 服务器的可访问性和性能的测试工具

[English](./README.en.md) | [中文](./README.md)

使用 Golang 编写支持 Windows、macOS、Linux。

CLI 和 GUI 是两个独立程序。CLI 负责终端压测，也可以调用配套 GUI 显示分析结果。桌面界面支持配置、查看进度、取消压测和分析结果。

**必须关闭所有代理软件的 Tun 模式、虚拟网卡模式，否则会影响测试结果。**

> 若出现多个服务器的测试延迟为小于5ms，请排查网络服务是否被当地运营商劫持的可能。

## 数据分析面板预览

![数据分析面板预览](https://github.com/user-attachments/assets/c743f7ba-4d77-4d16-8515-02c0dc99ddfa)

[数据分析面板，内含示例数据](https://bench.dash.2020818.xyz)

## 使用方式

![dnspy](https://github.com/user-attachments/assets/a499d2fc-ffcd-4b71-a0dd-d6e5839792dd)

按系统架构下载独立的 CLI 或 GUI 产物。CLI 文件名以 `dns-benchmarkGo-cli-` 开头，GUI 文件名以 `dns-benchmarkGo-gui-` 开头。[发布页面](https://github.com/NtskwK/dns-benchmarkGo/releases)

| 系统 | GUI 启动方式和要求 |
| --- | --- |
| Windows | 双击 GUI 版 `.exe`，需要 WebView2。CLI 版 `.exe` 从终端运行。 |
| macOS | 下载对应架构的 GUI 可执行文件。首次运行前用 `chmod +x` 添加执行权限，然后在终端运行，例如 `./dns-benchmarkGo-gui-macos-arm64`。需要 macOS 13 或更新版本。 |
| Linux | 用 `sudo apt install ./<GUI包>.deb` 安装后，从应用菜单打开 **DNS Benchmark**。GUI 需要 GTK 4.14+ 和 WebKitGTK 6.0。CLI 可以在无桌面的 Linux 上独立运行。 |

在 macOS 上运行 `make build` 后，在终端运行 `release/dns-benchmarkGo-gui-macos-*` 中对应架构的文件即可打开 GUI，运行对应的 `release/dns-benchmarkGo-cli-macos-*` 即可使用 CLI。下文用 `dns-benchmarkGo` 指代 CLI 命令。

可以在 GUI 中导入和保存 JSON，也可以将结果路径作为 GUI 可执行文件的唯一参数。例如 Windows amd64 使用 `.\dns-benchmarkGo-gui-windows-amd64.exe "results.json"`，Apple 芯片 Mac 使用 `./dns-benchmarkGo-gui-macos-arm64 "results.json"`。

默认同时测试最多 20 台服务器，每台服务器并发发送 10 个查询。用 `-w` 调整同时测试的服务器数，用 `-c` 调整每台服务器的并发数。

测试完成后会输出到当前目录下形如 `dnspy_result_2024-11-07-17-32-13.json` 的 JSON 文件中。

压测结束后输入 `Y` 或直接回车，会打开本次测试的分析面板。也可以运行 `dns-benchmarkGo 结果.json` 分析已有结果。CLI 会查找同目录或 PATH 中的 GUI。如果找不到 GUI、启动失败或 30 秒内未就绪，CLI 会在 `http://127.0.0.1:8007` 提供分析页面并尝试打开浏览器。输入 `n` 会在保存 CLI 结果后直接退出。

### 基准结果变更

查询采样率现固定为 100%，延迟使用小数毫秒。已有 JSON 可以直接打开。比较不同版本生成的 QPS 或排名时，请用同一版本和相同参数重新测试。

### 源码模式下运行

#### 1. 克隆本仓库并初始化子模块

  ```bash
  git clone --recurse-submodules https://github.com/NtskwK/dns-benchmarkGo.git
  cd dns-benchmarkGo
  ```

  如果已经克隆了仓库，可以使用以下命令初始化子模块：

  ```bash
  git submodule update --init --recursive
  ```

#### 2. 构建前端并运行

安装 Go 1.27.3 和 Node.js（建议使用 22 LTS）。使用 `web/package.json` 声明的 pnpm 版本，例如通过 Corepack 在 `web` 目录运行以下命令。

  ```bash
  cd web
  corepack pnpm install --frozen-lockfile
  corepack pnpm build
  cd ..
  go run ./cmd/dns-benchmarkGo-gui
  ```

如果已在 PATH 中安装对应版本的 pnpm，也可以在仓库根目录执行 `make run` 启动 CLI，或执行 `make run-gui` 启动 GUI。

## 可用参数

```batch
$dns-benchmarkGo --help

参数说明:
  -c, --concurrency int   每个测试并发数
                           (default 10)
  -d, --domains string    要批量测试的域名数据存储的文件路径
                          文件内部格式是一行一条
                          不修改则使用内置的10000个热门域名
                           (default "@sampleDomains@")
  -t, --duration int      每个测试持续时间,单位秒
                           (default 10)
  -f, --file string       要批量测试的服务器数据存储的文件路径
                          必须是相对当前程序工作路径的文件路径
                          文件内部格式是一行一条

  -g, --geo string        独立功能: 使用 GeoIP 数据库进行 IP 或域名归属地查询

      --json              以json格式输出日志

  -l, --level string      日志级别
                          可选 debug,info,warn,error,fatal,panic
                           (default "info")
      --no-aaaa           每个测试不解析 AAAA 记录

  -o, --output string     输出结果的文件路径
                          必须是相对当前程序工作路径的文件路径
                          不指定则输出到当前工作路径下的 dnspy_result_<当前时间>.json

      --prefer-ipv4       在DNS服务器的域名转换为IP地址过程中优先使用IPv4地址
                           (default true)
  -s, --server strings    手动指定要测试的服务器,支持多个

  -w, --worker int        同一时间测试多少个 DNS 服务器
                           (default 20)
```

## 编译

编译所需环境：

- 需要 `go.mod` 要求的 Go 版本、Node.js、`web/package.json` 声明版本的 pnpm 和 `make`。可选的地理数据更新需要 `curl`。

- 能够访问 Github 下载资源文件

- 若在Windows出现以下问题，请改用`gitbash`执行命令内容。

> 'GOOS' is not recognized as an internal or external command,
operable program or batch file.

### 编译过程

#### 1. 克隆本仓库并初始化子模块

  ```bash
  # 克隆本仓库（包含子模块）
  git clone --recurse-submodules https://github.com/NtskwK/dns-benchmarkGo.git
  cd dns-benchmarkGo
  ```

  如果已经克隆了仓库，可以使用以下命令初始化子模块：

  ```bash
  git submodule update --init --recursive
  ```

#### 2. 更新数据文件（可选）

  ```bash
  # 更新所有
  make update 
  # 更新geodata
  make update-geodata 
  # 更新 dnspyre 子模块
  make update-dnspyre
  ```

#### 3. 进行编译

  ```bash
  make build
  ```

## Thanks

- [dns-benchmark](https://github.com/xxnuo/dns-benchmark)
- [dnspyre](https://github.com/Tantalor93/dnspyre)
