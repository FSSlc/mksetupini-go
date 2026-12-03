# Changelog / 更新记录

## v0.4.1 — 2026-12-03
- Bilingual documentation in `docs/`, this changelog, git repository.
  新增中英文使用说明、更新记录，整理为 git 仓库。
- Warn when an old setup.zst/xz/bz2 is left next to setup.ini and not regenerated.
  旧的 setup.zst/xz/bz2 未重新生成时给出警告。

## v0.4.0 — 2026-12-01
- Fix setup.exe `syntax error, unexpected $end, expecting COMMA or NL`: whitespace handling now matches Python (Unicode whitespace such as U+00A0 / U+3000 is a separator).
  修复 setup.exe 报 `unexpected $end`：空白字符处理与 Python 一致（不间断空格、全角空格等视为分隔符）。
- Safety pass before writing: non-ASCII characters outside quotes are removed with a warning.
  写文件前做安全检查：引号外的非 ASCII 字符会被清除并警告。
- New `--check-ini FILE` (also .xz/.zst/.bz2). / 新增 `--check-ini`。

## v0.3.0 — 2026-12-01
- Every calm check is lenient by default; `--strict` restores calm's behaviour.
  calm 的全部检查默认宽松；`--strict` 恢复 calm 行为。
- Broken hints are repaired and used. / 有语法错误的 hint 自动修正后使用。

## v0.2.0 — 2026-12-01
- Lenient mode for naming, missing source, timestamp ordering and similar checks.
  命名、缺源码包、时间戳顺序等检查改为宽松。

## v0.1.0 — 2026-11-30
- First release: Go port of calm `mksetupini`, `--compress`, `--timestamp`, `--no-aarch64-restriction`.
  首个版本：calm `mksetupini` 的 Go 移植。

---
Note / 说明：v0.1.0–v0.3.0 were developed before the project was put under git; their commits were
rebuilt from the release notes and each builds and passes its own tests.
v0.1.0–v0.3.0 开发时尚未纳入 git，对应提交是按当时的发布说明重建的，每个提交都能编译并通过自身测试。
