# mksetupini-go 使用说明

[English](usage.en.md) · 中文

## 1. 它是做什么的

`mksetupini` 扫描本地 Cygwin 发布目录（各个包的 tar 包 + `.hint` 描述文件），生成 Cygwin 安装程序
`setup-x86_64.exe` 所需的索引文件 `setup.ini`（以及可选的 `setup.xz` / `setup.zst` / `setup.bz2`）。
有了它，就可以把任意一个本地目录或内网 HTTP 服务器当作 Cygwin 自定义源。

本工具是 Cygwin 官方工具 calm 中 `mksetupini` 的 Go 移植：

- 单个静态二进制（`CGO_ENABLED=0`），不依赖 Python / glibc 版本，CentOS 7 可直接运行；
- 加 `--strict` 时，输出与 calm 逐字节一致（时间戳行除外）；
- 默认“宽松模式”：calm 会判为致命的问题只给警告，尽量生成可用的 setup.ini。

## 2. 安装

### 2.1 直接使用预编译二进制

```sh
# CentOS 7 / 任意 x86_64 Linux
install -m 755 mksetupini-linux-amd64 /usr/local/bin/mksetupini
mksetupini --version
```

| 文件 | 平台 |
|---|---|
| `mksetupini-linux-amd64` | x86_64 Linux（含 CentOS 7） |
| `mksetupini-linux-arm64` | aarch64 Linux |
| `mksetupini-windows-amd64.exe` | Windows x64 |

### 2.2 从源码编译

需要 Go ≥ 1.25（只有编译机需要，目标机不需要）。

```sh
git clone <本仓库> mksetupini-go && cd mksetupini-go
make test          # 运行全部测试
make build         # 生成 bin/mksetupini（本机平台）
make dist          # 生成 dist/ 下三个平台的静态二进制
# 没有 make 时：
./build.sh 0.4.0   # 版本号写进 --version
```

`make` 的版本号取自 `git describe --tags`，例如 `v0.4.0`。

## 3. 准备发布目录

目录结构与官方镜像相同：

```
/srv/cygwin/                         ← --releasearea
├── x86_64/
│   ├── setup.ini                    ← 生成的索引（--inifile）
│   ├── setup.zst / setup.xz         ← 可选（--compress）
│   └── release/
│       ├── bash/
│       │   ├── bash-5.2.21-1.tar.xz
│       │   ├── bash-5.2.21-1.hint
│       │   ├── bash-5.2.21-1-src.tar.xz
│       │   ├── bash-5.2.21-1-src.hint
│       │   └── sha512.sum           ← 可选，存在时直接使用其中的校验值
│       └── ...
└── noarch/
    └── release/...                  ← 与架构无关的包
```

要点：

- 每个 tar 包必须有同名 `.hint`（宽松模式下缺 hint 的版本会被跳过并给出警告）；
- 支持 `.tar.xz / .tar.zst / .tar.gz / .tar.bz2`；
- tar 包的路径会原样写进 `setup.ini` 的 `install:` 行（相对于 `--releasearea`），所以客户端看到的目录结构必须和这里一致。

## 4. 生成索引

最常用的命令：

```sh
mksetupini --arch x86_64 \
           --releasearea /srv/cygwin \
           --inifile /srv/cygwin/x86_64/setup.ini \
           --compress xz,zst \
           --setup-version 2.926
```

生成后建议检查一遍：

```sh
mksetupini --check-ini /srv/cygwin/x86_64/setup.zst   # 输出 OK 即可被 setup.exe 解析
```

### 4.1 全部参数

| 参数 | 说明 |
|---|---|
| `--arch ARCH` | 必填。`x86_64`、`aarch64` 或 `x86` |
| `-u, --inifile FILE` | 必填。输出文件，通常是 `<releasearea>/<arch>/setup.ini` |
| `--releasearea DIR` | 发布目录根，默认 `/var/ftp/pub/cygwin` |
| `--compress xz,zst,bz2` | 另外生成压缩版。**setup.exe 优先读取 setup.zst > setup.xz > setup.bz2 > setup.ini** |
| `--setup-version VER` | 写入 `setup-version:`（setup.exe 据此提示有无新版安装程序） |
| `--release NAME` | 写入 `release:` |
| `--disable-check LIST` | 关闭指定检查，逗号分隔或多次给出：`missing-curr`、`missing-depended-package`、`missing-obsoleted-package`、`missing-required-package`、`curr-most-recent`、`missing-build-depended-package` |
| `--strict` | 完全按 calm 的规则：任何错误都不写 setup.ini |
| `--ignore-errors` | 仅配合 `--strict`：读包阶段出错仍继续 |
| `--check-ini FILE` | 不生成，只检查已有的 setup.ini / .xz / .zst / .bz2 中 setup.exe 无法解析的字符，有问题时退出码为 1 |
| `--no-aarch64-restriction` | calm 在 aarch64 上只输出 base 相关包，加此参数取消该限制 |
| `--timestamp SECS` | 固定生成时间（也读取环境变量 `SOURCE_DATE_EPOCH`），便于复现 |
| `--stats` | 打印分类统计 |
| `-v` / `-vv` | 显示 INFO / DEBUG 日志（宽松模式下被降级的问题在 `-v` 下可见） |
| `--version` | 打印版本 |

### 4.2 退出码

| 退出码 | 含义 |
|---|---|
| 0 | 成功（宽松模式下可能伴随警告） |
| 1 | 生成失败；或 `--check-ini` 发现问题 |
| 2 | 参数错误；或 `--check-ini` 无法读取文件 |

## 5. 宽松模式与严格模式

默认是宽松模式（v0.3.0 起，calm 的所有检查都不致命）：

- 包名 / 版本号 / 文件名不规范：照常读取，或只跳过那个文件 / 版本；
- 缺 hint、同版本重复 tar 或 hint、源码包里混了安装包：跳过对应文件或版本；
- hint 语法错误：自动修正后使用（内嵌双引号改单引号、sdesc 合并为一行、缺 category 补 `Misc`、缺 sdesc 用包名、非法 UTF-8 替换为 U+FFFD）；
- 依赖缺失、缺源码包、时间戳顺序不对等：只警告；
- 写文件前做一次安全检查：引号外的非 ASCII 字符会被处理（Unicode 空白改为空格，其他删除），并给出带行号和包名的警告，确保 setup.exe 能解析。

需要和官方 calm 完全一致时加 `--strict`。

## 6. 发布给 Windows 客户端

### 6.1 通过 HTTP

```sh
# 任意静态文件服务器即可，例如：
cd /srv/cygwin && python3 -m http.server 8080
# 或 nginx：location /cygwin/ { alias /srv/cygwin/; autoindex on; }
```

Windows 上：

```bat
setup-x86_64.exe -X -O -s http://192.168.1.10:8080/
```

### 6.2 通过本地目录 / 共享

```bat
setup-x86_64.exe -X -O -s file:///D:/cygwin-mirror/
```

常用的 setup.exe 参数：

| 参数 | 含义 |
|---|---|
| `-X` | 不校验签名（本工具不生成 `setup.ini.sig`，必须加） |
| `-O` | 只使用 `-s` 指定的源，不下载官方镜像列表 |
| `-s URL` | 源地址，指向包含 `x86_64/` 的那一级目录 |
| `-q` | 无人值守安装 |
| `-P pkg1,pkg2` | 额外安装的包 |
| `-R C:\cygwin64` | 安装目录 |
| `-l D:\cygpkgs` | 本地下载缓存目录 |

## 7. 定期更新

```sh
# /etc/cron.d/mksetupini：每小时重建一次
0 * * * * root /usr/local/bin/mksetupini --arch x86_64 --releasearea /srv/cygwin --inifile /srv/cygwin/x86_64/setup.ini --compress xz,zst >>/var/log/mksetupini.log 2>&1
```

## 8. 常见问题

**setup.exe 报 `syntax error, unexpected $end, expecting COMMA or NL`**
setup.ini 里引号外有非 ASCII 字符（多见于 hint 的 `requires:` 中混入不间断空格）。v0.4.0 已修复：升级后重新生成即可。可用 `mksetupini --check-ini setup.zst` 找到具体行号和包名。

**改了包，setup.exe 却看不到**
1. 目录里还留着旧的 `setup.zst` / `setup.xz`（例如从官方镜像同步来的）：setup.exe 会优先用它们。生成时加 `--compress xz,zst`，或删掉旧文件（本工具检测到时会警告）；
2. setup.exe 会在本地下载目录（`-l`，默认是 setup.exe 所在目录）下按源地址缓存 setup.ini，删掉对应的 `http%3a%2f%2f...` 目录再试。

**提示 `package 'xxx' doesn't have any versions`**
该包只有 hint 没有 tar 包（或 tar 都被跳过了），不会写入 setup.ini，可加 `-v` 查看原因。

**依赖缺失警告很多**
镜像不完整时常见，不影响生成；被依赖的包客户端装不上。可用 `--disable-check missing-required-package` 关闭这类提示。

## 9. 与 calm 的差异

| 项目 | 说明 |
|---|---|
| 默认宽松 | 见第 5 节；`--strict` 与 calm 一致 |
| `--pkglist`、`--spell`、签名 | 未实现 |
| license SPDX 校验 | 未实现（不影响 setup.ini 内容） |
| calm 会崩溃的几处 | 改为正常报错 |
| 遍历顺序 | 目录按名称排序（只影响日志顺序） |
| 发布目录不存在 | 直接报错（calm 会写出空 setup.ini） |
| 额外功能 | `--compress`、`--check-ini`、`--timestamp`、`--no-aarch64-restriction` |

## 10. 开发与测试

```sh
go test ./...
# 与 Python calm 做差分测试（需要 calm 源码和其 Python 依赖）
export PYTHONPATH=/path/to/calm
python3 testdata/gen/gen_tree.py /tmp/tree 1
testdata/gen/difftest.sh bin/mksetupini /path/to/calm python3 /tmp/tree
```

- `testdata/calm/`：calm 自带测试仓库与 calm 生成的期望输出；
- `testdata/fixtures/`：版本比较、依赖串、hint 解析的 calm 金标准结果；
- `testdata/tarcases/`：压缩包边界用例；
- `testdata/gen/`：随机仓库生成器与差分测试脚本。
