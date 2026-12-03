# mksetupini-go

Generate Cygwin `setup.ini` for a local or intranet mirror — a static Go port of calm's `mksetupini`.
为本地 / 内网 Cygwin 源生成 `setup.ini` —— calm `mksetupini` 的 Go 静态移植版。

- 📖 [User guide (English)](docs/usage.en.md)
- 📖 [使用说明（中文）](docs/usage.zh-CN.md)
- 📝 [CHANGELOG](CHANGELOG.md)

## Quick start / 快速开始

```sh
# build / 编译（Go >= 1.25）
make test && make dist            # dist/mksetupini-linux-amd64 ...

# generate / 生成索引
mksetupini --arch x86_64 --releasearea /srv/cygwin \
           --inifile /srv/cygwin/x86_64/setup.ini --compress xz,zst

# verify / 校验 setup.exe 能否解析
mksetupini --check-ini /srv/cygwin/x86_64/setup.zst
```

On Windows / Windows 客户端：

```bat
setup-x86_64.exe -X -O -s http://<server>/
```

`-X` is required: no `setup.ini.sig` is generated. / 必须加 `-X`：本工具不生成签名文件。

## Highlights / 特点

| | |
|---|---|
| Single static binary, runs on CentOS 7 | 单个静态二进制，CentOS 7 可用 |
| `--strict`: byte-identical to calm | `--strict`：与 calm 逐字节一致 |
| Lenient by default: bad packages skipped, broken hints repaired | 默认宽松：坏包跳过、hint 自动修正 |
| Output always parseable by setup.exe | 输出保证 setup.exe 可解析 |

## License / 许可证

MIT, same as calm. See [LICENSE](LICENSE). 与 calm 相同，MIT 许可。
