# mksetupini-go

用 Go 重写的 [calm](https://cygwin.com/git/?p=cygwin-apps/calm.git) `mksetupini`：扫描本地 Cygwin 发布目录（tar 包 + `.hint` 文件），生成 `setup.ini`，供 `setup-x86_64.exe` 作为本地源使用。

只包含“生成索引”这一项功能；不含签名、上传、vault、维护者数据库等 calm 的其他部分。

## 特点

- 纯 Go、`CGO_ENABLED=0` 静态编译，单个二进制，不依赖 glibc / Python，可直接在 CentOS 7（内核 3.10）上运行
- 输出与 calm 逐字节一致（时间戳行除外），命令行参数兼容
- 支持 `.tar.xz / .zst / .gz / .bz2`（`.lzma` 与 calm 一样会报 NotImplementedError 但不影响生成）
- 读取 `sha512.sum`（存在时直接用其中的校验值，否则现算）

## 编译

```sh
./build.sh 0.1.0          # 产出 dist/mksetupini-linux-amd64 等静态二进制
go test ./...             # 单元 + 与 calm 的金标准对比测试
```

需要 Go ≥ 1.25（编译机即可，目标机不需要 Go）。

## 用法

```sh
mksetupini --arch x86_64 --releasearea /srv/cygwin --inifile /srv/cygwin/x86_64/setup.ini \
           --compress xz,zst --setup-version 2.941
```

目录结构与官方镜像一致：

```
/srv/cygwin/
  x86_64/release/<包>/<包>-<版本>-<发布>[-x86_64].tar.xz  + 同名 .hint
  noarch/release/...
  src/release/...            （源码包也可以放在 x86_64/release 下）
```

| 参数 | 说明 |
|---|---|
| `--arch` | `x86_64`、`aarch64` 或 `x86`（必填） |
| `-u, --inifile` | 输出文件（必填） |
| `--releasearea` | 发布目录根，默认 `/var/ftp/pub/cygwin` |
| `--disable-check` | 关闭检查，可逗号分隔或重复：`missing-curr, missing-depended-package, missing-obsoleted-package, missing-required-package, curr-most-recent, missing-build-depended-package` |
| `--check-ini FILE` | 只检查已有 setup.ini（可为 .xz/.zst/.bz2）里 setup.exe 无法解析的字符，然后退出 |
| `--strict` | 完全按 calm 行为：命名不规范、缺源码包、时间戳顺序等都算致命错误，不写 setup.ini |
| `--ignore-errors` | 仅在 `--strict` 下有意义：读包阶段出错时仍继续 |
| `--release` / `--setup-version` | 写入 `release:` / `setup-version:` |
| `--stats` | 打印分类统计 |
| `-v` / `-vv` | 显示 INFO / DEBUG 日志 |
| `--compress xz,zst,bz2` | 额外生成 `setup.xz` 等（setup.exe 会优先下载压缩版） |
| `--no-aarch64-restriction` | calm 目前会在 aarch64 上隐藏非 base 相关包，加此参数可取消 |
| `--timestamp` | 固定生成时间（也读取 `$SOURCE_DATE_EPOCH`），便于复现 |

客户端：`setup-x86_64.exe -X -s file:///...` 或 http 地址。`-X` 跳过签名校验（本工具不生成 `setup.ini.sig`）。

## 默认宽松模式（v0.2.0 起）

不加 `--strict` 时：

- 版本号含 `-`、含非法字符、不以数字开头、sdesc 以包名开头：不再算错，只在 `-v` 下提示
- 缺源码包、新版本时间戳比老版本旧（curr-most-recent）、源码包没有对应安装包、同源包当前版本不一致、空安装包未归入 _obsolete：不再算错，只在 `-v` 下提示
- 依赖缺失、external-source 不存在、arch 不兼容等：打印警告，继续生成
- 读包阶段（v0.3.0 起全部宽松）：
  - 目录里没有 .hint、多余文件、目录结构不符：警告，跳过那个目录 / 文件
  - 包名不规范（含非法字符、`-数字`、以 -src 结尾）：照常读取
  - 文件名不符合命名约定、某版本有 tar 没 hint、同版本多个 tar / hint、源码包里混了安装包：只跳过那个文件或版本
  - hint 语法错误（未知键、重复键、sdesc 多行、引号嵌套、非 UTF-8、缺 category/sdesc 等）：照常使用，并自动修正成 setup.exe 能解析的形式（内嵌双引号改单引号、sdesc 合并为一行、缺 category 补 Misc、缺 sdesc 用包名）
  - override.hint 解析失败：忽略它
  - 包里一个可用版本都没有：跳过该包
- 发布目录不存在时直接报错退出（calm 会写出一个空 setup.ini）

## 与 calm 的差异

| 项目 | 说明 |
|---|---|
| `--pkglist`、`--spell` | 未实现（依赖维护者数据库 / 拼写词典） |
| license SPDX 校验 | 未实现（calm 也只在装了 license_expression 时做，不影响 setup.ini 内容） |
| calm 会崩溃的几处 | 改为正常报错：hint 中有 ldesc 但缺 sdesc；`replace-versions` 列出了可安装版本；`--stats` |
| “source has no non-empty install tarfiles” | calm 在该消息里引用了错误的变量，打印的版本号不对；这里打印正确的版本 |
| 遍历顺序 | 目录按名称排序遍历（calm 依赖文件系统顺序），只影响日志顺序 |

## 测试

- `testdata/calm/`：calm 自带测试仓库 + calm 生成的期望输出（x86_64 / aarch64 / 严格模式日志）
- `testdata/fixtures/`：calm 对 3000+ 组版本比较、1500 组依赖串、2500 个 hint 文件的输出
- `testdata/tarcases/`：47 个压缩包边界用例（空包、截断、扩展名不符等）
- `testdata/gen/`：随机仓库生成器 + 与 calm 的差分测试脚本 `difftest.sh`（以 `--strict` 对比）

许可证：calm 为 MIT 许可，本移植沿用 MIT。

## 真实数据验证

从 mirrors.kernel.org 取 2379 个真实 Cygwin 包（9761 个 .hint/小包 + 按真实大小占位的大包）组成 x86_64 发布目录，calm 与本工具生成的 setup.ini **逐字节一致**，日志一致；本工具耗时约 1.5 秒。

与官方 setup.ini 相比，唯一的系统性差别是官方会给无人维护的包追加 `Unmaintained` 分类（来自维护者列表 `--pkglist`，本工具未实现）；另外官方镜像不发布 `override.hint`，所以镜像下来的目录生成不出 `replace-versions:`。


## setup.exe 报 `syntax error, unexpected $end, expecting COMMA or NL`（v0.4.0 修复）

原因：setup.exe 的词法分析器在引号外遇到非 ASCII 字节（如 hint 的 `requires:` 里混入的不间断空格 U+00A0、全角空格 U+3000）时，会把它当成文件结尾。calm（Python）的 `\s` / `split()` 会把这些 Unicode 空白当分隔符吃掉，旧版 Go 移植只认 ASCII 空白，于是把它原样写进了 `depends2:` 行。

修复：
- 所有从 calm 移植的正则与 split 改为与 Python 一致的 Unicode 空白定义；
- 写 setup.ini 前做一遍安全检查：引号外的非 ASCII 字符（空白改空格、其他删除），并给出警告（行号 + 包名）；
- 新增 `--check-ini FILE`：检查已有的 setup.ini / setup.xz / setup.zst / setup.bz2，列出 setup.exe 无法解析的位置，有问题时退出码 1。
