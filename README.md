# bcdl

> **本项目仅供学习，请勿用于其他用途。** 请遵守 Bandcamp 的服务条款及版权要求。

bcdl 是一个命令行 Bandcamp 音乐下载工具，支持下载单个曲目、整张专辑，以及一次处理多个公开链接。它从 Bandcamp 公开页面中解析曲目信息，下载页面提供的 128kbps MP3 流，并写入标题、艺人、专辑、曲目号和封面等 ID3 标签。

## 功能概览

- 支持 Bandcamp 专辑页和单曲页
- 一次可以传入多个链接，单个链接失败不影响后续链接
- 专辑内曲目并发下载，默认并发数为 5，可通过 `--pool` 调整
- `--info` 只解析并打印信息，不下载文件
- `--tmp` 下载到当前目录下的 `tmp` 子目录
- 自动创建 `<艺人>/<专辑>/` 目录结构
- 下载完成后写入 ID3 标签，并尽可能写入封面
- 使用 logrus Console 文本格式输出带 ANSI 颜色的日志
- 先写入临时文件，完成后再原子重命名，失败不会留下半截音频文件
- 支持通过环境变量使用 HTTP、HTTPS 或 SOCKS5 代理

## 环境要求

- 从源码安装或构建：Go 1.27 或更高版本
- 使用 Release 二进制：不需要本机安装 Go
- 能够访问 Bandcamp 页面及其音频、图片 CDN
- 测试需要本地 Go 环境，但不会访问真实 Bandcamp

`bcdl` 只处理公开页面中提供的 128kbps MP3 流，不支持 FLAC、其他码率、登录后才能访问的页面或购买后的无损下载。

## 安装

### 使用 `go install`

```shell
go install github.com/caiknife/bcdl/bcdl@latest
```

安装后请确认 `$(go env GOPATH)/bin`（Windows 通常为 `%USERPROFILE%\go\bin`）在 `PATH` 中。

> `go install` 拉取源码属于 Go 工具链的网络请求，主要受 `GOPROXY` 配置影响；这与 bcdl 运行时访问 Bandcamp 的请求是两个不同环节。若安装阶段也受网络限制，请另行配置 Go 的 `GOPROXY` 或 Go 工具链使用的代理。

### 下载 Release

前往 [Releases 页面](https://github.com/caiknife/bcdl/releases) 下载与操作系统、CPU 架构匹配的压缩包，解压后将 `bcdl` 放到 `PATH` 中即可。

### 从源码构建

```shell
git clone https://github.com/caiknife/bcdl.git
cd bcdl
make build
./out/bcdl --help
```

Windows 下如果没有 `make`，可以直接构建：

```powershell
go build -o bcdl.exe ./bcdl
.\bcdl.exe --help
```

## 快速开始

下载专辑：

```shell
bcdl "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

下载单曲：

```shell
bcdl "https://shirttailstompers.bandcamp.com/track/sweets"
```

先只查看解析结果，不下载文件：

```shell
bcdl --info "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

默认情况下，文件会保存到**执行命令时所在目录**下的 `<艺人>/<专辑>/` 中。日志采用 logrus 的彩色文本 Console 格式，日志和 `--info` 的输出写到标准错误（stderr），不会混入标准输出。

## 命令行用法

```text
bcdl [全局选项] <专辑或单曲链接>...
```

### 选项

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `-i, --info` | `false` | 只请求并解析页面，打印艺人和曲目信息，不下载、不写标签、不创建音频目录 |
| `-t, --tmp` | `false` | 下载到当前目录下的 `tmp/`，而不是当前目录本身 |
| `-p, --pool N` | `5` | 单个链接内同时下载的曲目数量，必须大于 0 |
| `-h, --help` | - | 显示帮助 |

`--pool` 控制的是一个专辑或单曲链接内部的曲目并发数，不会把多个输入链接并行处理。多个输入链接按命令行顺序逐个处理。

### 链接格式

目前只接受标准的 Bandcamp 艺人子域名链接：

```text
https://<artist>.bandcamp.com/album/<slug>
https://<artist>.bandcamp.com/track/<slug>
```

规则如下：

- 必须使用 `https`
- 只支持 `<artist>.bandcamp.com` 形式的主机名，多级子域名和其他自定义域名不接受
- 路径必须是 `/album/<slug>` 或 `/track/<slug>`
- 链接末尾的 `/` 会被忽略
- 查询参数和 `#fragment` 会被忽略，抓取时使用规范化后的链接
- 不能带用户信息、端口或额外路径段

链接必须指向具体的专辑或单曲页面，不能是艺人主页、音乐列表页或 Bandcamp 首页。

### 示例

```shell
# 一次解析多个链接；某个链接失败后会继续处理后面的链接
bcdl "https://example.bandcamp.com/album/one" \
     "https://example.bandcamp.com/track/two"

# 下载到 ./tmp，并限制每张专辑最多同时下载 3 首
bcdl --tmp --pool 3 "https://example.bandcamp.com/album/one"
bcdl -t -p 3 "https://example.bandcamp.com/album/one"

# 只查看信息
bcdl -i "https://example.bandcamp.com/track/two"

# 查看帮助
bcdl --help
```

## 保存位置与文件命名

默认目标目录是当前工作目录；使用 `--tmp` 后目标目录是当前工作目录下的 `tmp/`。程序不会自动切换到用户的家目录或音乐库目录。

目标目录中的结构如下：

```text
<目标目录>/
└── <艺人>/
    └── <专辑>/
        ├── 01 - <艺人> - <曲目标题>.mp3
        └── 02 - <艺人> - <曲目标题>.mp3
```

曲目号大于 0 时，文件名为：

```text
<两位曲目号> - <艺人> - <曲目标题>.mp3
```

曲目号为 0 或缺失时（例如独立的试听单曲），不添加数字前缀：

```text
<艺人> - <曲目标题>.mp3
```

`--info` 中显示的曲目编号与实际文件名使用同一份曲目数据。单曲页面如果属于某张专辑，其专辑名通常会取所属专辑名；找不到所属专辑时退回使用单曲标题。

为了避免不同系统下出现非法路径，文件名和目录名会经过清理：

- 控制字符以及 `< > : " / \ | ? *` 会被替换为逗号分隔符
- 连续空白会合并，首尾空格和尾部点会被移除
- Windows 保留设备名（如 `CON`、`NUL`、`COM1`）会加上 `_` 前缀
- 单个路径组件过长时按 UTF-8 字节边界截断
- 缺失的名称会使用 `Unknown Artist`、`Unknown Album` 或 `Unknown Track`

### ID3 标签

成功下载的 MP3 文件会写入以下标签：

| 标签 | 内容 |
| --- | --- |
| `TIT2` | 曲目标题 |
| `TPE1` | 艺人 |
| `TALB` | 专辑名 |
| `TRCK` | 曲目号；只有曲目号大于 0 时写入 |
| `APIC` | 页面封面（作为 Front Cover，根据实际图片内容检测 MIME 类型） |

文字标签使用 UTF-8 编码。

## 下载行为

1. 请求 Bandcamp 页面，从页面的 `data-tralbum` 数据中读取艺人、专辑、曲目和 `mp3-128` 下载地址。
2. 对每个曲目先确保封面已经获取（同一批共享封面只请求一次），再下载音频、写入 ID3 标签。
3. 音频先写入目标目录内的隐藏临时文件 `.bcdl-*.part`，完成标签后再重命名到最终路径。
4. HTTP 状态不是 2xx、响应为空、封面不是有效图片或标签写入失败都会导致当前曲目失败；已经创建的临时文件会被清理，不会留下半截文件。
5. 同一链接内的多个曲目会并发下载；某个曲目失败不会丢弃其他已经成功的曲目，但最终会返回错误。

行为说明：

- 已存在且大小大于 0 的文件会直接跳过，不会重新下载，也不会重新检查或补齐标签。
- 已存在但大小为 0 的占位文件会重新下载并覆盖。
- 没有断点续传。正常失败会删除临时文件，重新运行会从零开始下载。
- 下载失败不会自动重试；请修复网络或链接后重新执行命令。
- 下载不会并行处理多个输入链接，但会按顺序处理完所有输入链接。
- Bandcamp 页面和封面响应分别限制为 10 MiB；音频流没有设置总大小上限。
- 等待 HTTP 响应头的最长时间为 30 秒，响应体传输没有统一的整体超时。可以用 `Ctrl+C` 中断，程序会取消正在进行的请求并清理正常的失败路径。
- 如果进程被强制终止或机器断电，可能会残留 `.bcdl-*.part` 临时文件；确认没有正在运行的 bcdl 后可以手工删除。

### 退出状态

- 所有输入链接成功，或只执行 `--help`：退出码为 `0`
- 缺少链接、链接无效、`--pool` 非正数、下载或解析失败：退出码为 `1`
- 多个链接中某个失败时，仍会继续执行后面的链接，最后以退出码 `1` 结束

## 使用代理下载

Bandcamp 及音频 CDN 在部分网络环境下无法直接访问。`bcdl` 的 HTTP 请求默认使用 Go 标准库的代理环境变量，页面、封面和音频请求都会使用同一个代理设置。

### 命令行：通过环境变量设置

**命令行程序没有 `--proxy` 参数**，不要给 `bcdl` 传入 `--proxy`。请在运行命令前设置以下环境变量：

| 环境变量 | 作用 |
| --- | --- |
| `HTTP_PROXY` | 访问 `http://` 地址时使用的代理 |
| `HTTPS_PROXY` | 访问 `https://` 地址时使用的代理；Bandcamp 页面和音频通常使用这一项 |
| `NO_PROXY` | 不使用代理的主机列表，逗号分隔 |

小写形式 `http_proxy`、`https_proxy`、`no_proxy` 也可以使用。`ALL_PROXY` 不会被 Go 的这套机制读取，请显式设置 `HTTP_PROXY` 和 `HTTPS_PROXY`。

代理地址应指向正在运行的代理客户端；下面的端口只是示例，请替换为实际端口：

- HTTP 代理地址：`http://127.0.0.1:7890`
- HTTPS 代理地址：`https://127.0.0.1:7890`（仅当代理客户端本身支持 TLS 连接时使用）
- SOCKS5 代理：`socks5://127.0.0.1:7897` 或 `socks5h://127.0.0.1:7897`
- 不写协议时，环境变量中的地址按 `http://` 处理

访问 HTTPS 目标时，通常仍把 `HTTPS_PROXY` 设置为 HTTP 代理地址，例如 `HTTPS_PROXY=http://127.0.0.1:7890`；Go 会通过 HTTP CONNECT 建立隧道。不要把“代理地址协议”和“目标网站协议”混为一谈。

如果代理需要用户名和密码，可以把凭据写进代理 URL，例如 `http://user:password@127.0.0.1:7890`。密码中的特殊字符需要做 URL 编码，请不要把真实密码提交到仓库或共享脚本中。

#### macOS / Linux（bash、zsh）

使用本地 HTTP 代理：

```shell
export HTTP_PROXY="http://127.0.0.1:7890"
export HTTPS_PROXY="http://127.0.0.1:7890"
export NO_PROXY="localhost,127.0.0.1"

bcdl "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

使用本地 SOCKS5 代理：

```shell
export HTTP_PROXY="socks5://127.0.0.1:7897"
export HTTPS_PROXY="socks5://127.0.0.1:7897"

bcdl "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

只在当前这一次命令中生效：

```shell
HTTPS_PROXY="http://127.0.0.1:7890" \
HTTP_PROXY="http://127.0.0.1:7890" \
bcdl "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

使用完毕后可以取消当前 shell 的代理变量：

```shell
unset HTTP_PROXY HTTPS_PROXY NO_PROXY http_proxy https_proxy no_proxy
```

#### Windows PowerShell

```powershell
$env:HTTP_PROXY = "http://127.0.0.1:7890"
$env:HTTPS_PROXY = "http://127.0.0.1:7890"
$env:NO_PROXY = "localhost,127.0.0.1"

bcdl "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

清除当前 PowerShell 会话中的变量：

```powershell
Remove-Item Env:HTTP_PROXY, Env:HTTPS_PROXY, Env:NO_PROXY -ErrorAction SilentlyContinue
```

#### Windows CMD

```bat
set HTTP_PROXY=http://127.0.0.1:7890
set HTTPS_PROXY=http://127.0.0.1:7890
set NO_PROXY=localhost,127.0.0.1

bcdl "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

### 先验证代理是否可用

建议先用 `--info` 检查页面能否正常解析，再下载音频：

```shell
HTTPS_PROXY="http://127.0.0.1:7890" \
bcdl --info "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

也可以分别用 `curl` 检查代理连通性：

```shell
# 本地 HTTP 代理
curl -x http://127.0.0.1:7890 -I "https://shirttailstompers.bandcamp.com/album/thats-my-kick"

# 本地 SOCKS5 代理
curl --socks5-hostname 127.0.0.1:7897 -I "https://shirttailstompers.bandcamp.com/album/thats-my-kick"
```

如果 `curl` 能访问但 `bcdl` 不能，优先检查：

1. 当前 shell 中实际生效的是 `HTTP_PROXY` 还是 `HTTPS_PROXY`
2. 代理地址协议和端口是否正确
3. `NO_PROXY` 是否意外包含了 `bandcamp.com` 或 `bcbits.com`
4. 是否误用了 `ALL_PROXY`，而没有设置 `HTTP_PROXY` / `HTTPS_PROXY`
5. 是否在设置环境变量后启动了一个新的 `bcdl` 进程

确认当前环境变量：

```shell
# macOS / Linux
env | grep -i '_proxy'

# PowerShell
Get-ChildItem Env: | Where-Object Name -match 'PROXY'
```

### 作为 Go 库调用：`OptionProxy`

如果直接使用 Go 包，可以在创建任务时显式指定代理：

```go
task, err := bcdl.NewTask(
    "https://artist.bandcamp.com/album/release",
    bcdl.OptionProxy("socks5://127.0.0.1:7897"),
)
if err != nil {
    return err
}
if err := task.DownloadContext(context.Background()); err != nil {
    return err
}
```

`OptionProxy` 的规则与命令行环境变量略有区别：

- 必须提供完整代理 URL，且包含协议和主机，例如 `http://127.0.0.1:7890`、`socks5://127.0.0.1:7897`
- 支持 `http`、`https`、`socks5`、`socks5h`
- 设置后会覆盖环境变量中的代理设置；不设置或传入空字符串时仍使用环境变量
- 代理地址不合法会在创建任务后的首次下载时报错

命令行和库模式都会让页面、封面和音频请求使用同一套代理设置。

## 常见问题

### 为什么执行后什么都没有下载？

先使用 `--info` 确认链接能被正常解析。普通下载时，已存在且非空的曲目会被跳过，日志中会出现“文件已经存在”。如果确实需要重新下载或重新写入标签，请先删除对应的 `.mp3` 文件，再重新运行命令。

### 为什么文件名没有 `01 -` 前缀？

只有曲目号大于 0 时才会添加数字前缀。没有曲目号的独立单曲会使用 `<艺人> - <标题>.mp3` 这种格式。

### 提示“请输入正确的BandCamp链接”

请使用浏览器地址栏中的标准专辑或单曲链接，并确认使用 `https`。目前不接受艺人自定义域名、非 Bandcamp 子域名、播放列表或主页链接。

### 提示“页面中未找到 Bandcamp 元数据”或解析失败

表示页面不是预期的 Bandcamp 页面、页面结构已经变化、页面需要登录/验证，或当前网络返回的是错误页面。先尝试 `--info`，并确认代理能访问页面。

### 提示“HTTP 请求失败”或连接超时

通常是网络或代理问题。确认 `HTTPS_PROXY` 已设置且代理客户端正在运行；也可以先重新执行 `--info`。下载响应体没有统一的总超时，速度较慢时命令可以继续运行，按 `Ctrl+C` 可取消。

### 为什么封面下载失败会导致曲目失败？

封面会写入 MP3 的 ID3 标签。封面请求失败或返回的不是图片时，该曲目会被视为失败并清理临时文件，从而避免生成标签不完整的文件。稍后重试即可。

### 能指定下载目录、断点续传或强制覆盖吗？

当前命令行没有这些选项：

- 默认下载到当前目录，`--tmp` 固定使用当前目录下的 `tmp/`
- 不支持断点续传
- 没有 `--force`；遇到已存在的非空文件只能手动删除后重试
- 不支持自定义文件名模板

### 会不会下载无损音乐？

不会。当前实现只读取 Bandcamp 页面 `data-tralbum` 中的 `mp3-128` 地址，也就是页面提供的 128kbps MP3 流。

## 已知限制

- 只支持标准的 `*.bandcamp.com` 专辑和单曲页面
- 不处理登录、购买、私密页面或地区限制
- 只下载页面提供的 128kbps MP3，不提供其他码率或 FLAC
- 没有断点续传、失败自动重试、下载目录参数或强制覆盖参数
- 非空文件会直接跳过，不校验已有文件是否损坏
- 页面和封面响应各自限制为 10 MiB
- 下载音乐时只写入标题、艺人、专辑、曲目号和封面标签，不抓取歌词、发行年份等额外元数据

## 开发与测试

主要文件：

| 文件 | 职责 |
| --- | --- |
| `bcdl/main.go` | 命令行入口、参数解析、信号处理和退出码 |
| `link.go` | Bandcamp 链接校验和规范化 |
| `site.go` | 页面抓取与 `data-tralbum` 元数据解析 |
| `http.go` | HTTP 客户端、代理、响应大小限制等公共能力 |
| `task.go` | 单个链接的任务编排 |
| `download.go` | 并发下载、临时文件、封面缓存和 ID3 标签写入 |
| `download_item.go` | 曲目数据结构、目录和文件命名 |
| `release.go` | 专辑/单曲统一的元数据模型 |
| `logging.go` | logrus 彩色文本 Console logger 配置 |

常用开发命令：

```shell
go test ./...
go test -race ./...
go vet ./...
make build
make check
```

`make check` 等价于运行 `go test ./...` 和 `go vet ./...`。如果本地安装了 `golangci-lint`，也可以执行：

```shell
golangci-lint run ./...
```

测试使用本地 `httptest` 服务器和临时目录，不会访问真实 Bandcamp，也不会改动实际曲库。测试覆盖链接校验、元数据解析、并发错误汇总、下载失败清理、文件命名和 ID3 标签写入等路径。
