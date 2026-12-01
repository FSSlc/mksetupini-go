#!/bin/bash
# Differential test: Go mksetupini vs calm's Python mksetupini.
# usage: difftest.sh GO_BINARY CALM_DIR PYTHON RELAREA [extra args...]
set -u
GO=$1 CALM=$2 PY=$3 REL=$4; shift 4
T=$(mktemp -d)
rc=0
for arch in x86_64 aarch64; do
  for seed in 0 1 2; do
    PYTHONHASHSEED=$seed PYTHONPATH=$CALM $PY -m calm.mksetupini --arch $arch --inifile $T/py.ini --releasearea $REL --release r "$@" -v 2>$T/py.log; prc=$?
    $GO --strict --arch $arch --inifile $T/go.ini --releasearea $REL --release r "$@" -v 2>$T/go.log; grc=$?
    [ $prc = $grc ] || { echo "RC differ $arch: py=$prc go=$grc"; rc=1; }
    for f in py go; do
      [ -f $T/$f.ini ] && sed -i '1s/at .*/at X./; s/^setup-timestamp: .*/setup-timestamp: X/' $T/$f.ini
      sed 's/^[^:]*: //' $T/$f.log | sed "s/^\\(package '[^']*' version '\\).*\\(' source has no non-empty\\)/\\1V\\2/" | sort > $T/$f.slog
    done
    if [ -f $T/py.ini ] || [ -f $T/go.ini ]; then
      diff -u $T/py.ini $T/go.ini >/dev/null || { echo "INI differ $arch seed=$seed"; diff -u $T/py.ini $T/go.ini | head -40; rc=1; }
    fi
    diff -u $T/py.slog $T/go.slog >/dev/null || { echo "LOG differ $arch seed=$seed"; diff -u $T/py.slog $T/go.slog | head -40; rc=1; }
    rm -f $T/py.ini $T/go.ini
  done
done
rm -rf $T
exit $rc
