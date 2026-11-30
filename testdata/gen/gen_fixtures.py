#!/usr/bin/env python3
"""Produce JSON fixtures from calm's Python implementation, used as golden
data by the Go unit tests.

usage: CALM=/path/to/calm gen_fixtures.py OUTDIR
"""
import json
import os
import random
import sys
import tempfile

sys.path.insert(0, os.environ['CALM'])

from calm import hint  # noqa: E402
from calm import package  # noqa: E402
from calm.version import SetupVersion  # noqa: E402

# disable license validation (not ported)
hint.licensing = None

r = random.Random(1234)
out = sys.argv[1]
os.makedirs(out, exist_ok=True)

# ---- versions
atoms = ['0', '00', '1', '01', '2', '10', '9', '100', 'a', 'b', 'rc', 'alpha', 'Z', '.', '-', '_', '+', '~', ':', 'git', '007']


def rand_version():
    return ''.join(r.choice(atoms) for _ in range(r.randint(1, 7)))


cases = []
known = ['1.0-1', '1.0-2', '1.0.1-1', '1.0a-1', '1.0-1a', '1:0.1-1', '2:1-1', '0:1.0-1', '1.10-1', '1.9-1',
         '1.010-1', '1.10-1', '', '-', '1.0', '1.0-', 'a-b-c', '3.6.0-0.1', '3.6.0-1']
for a in known:
    for b in known:
        cases.append([a, b])
for _ in range(3000):
    cases.append([rand_version(), rand_version()])
res = []
for a, b in cases:
    res.append({'a': a, 'b': b, 'cmp': SetupVersion(a).__cmp__(SetupVersion(b))})
with open(os.path.join(out, 'versions.json'), 'w') as f:
    json.dump(res, f, indent=0)

# ---- constraint lists
pieces = ['foo', 'bar', 'baz-devel', 'python-gi', 'python2-six', '(>= 1.0)', '(<2)', ',', ', ', ' ', '  ', 'libx (= 1.2)', '(', ')', 'perl5_032', '\t']
res = []
for _ in range(1500):
    s = ''.join(r.choice(pieces) for _ in range(r.randint(0, 8)))
    res.append({'in': s, 'out': package.process_package_constraint_list(s)})
for s in ['', 'a b c', 'b, a, c', 'a (>= 1) b (< 2) (> 3)', '(>= 1) a', 'python-gi python-cairo']:
    res.append({'in': s, 'out': package.process_package_constraint_list(s)})
with open(os.path.join(out, 'constraints.json'), 'w') as f:
    json.dump(res, f, indent=0)

# ---- hint files
lines = [
    'sdesc: "A thing"', 'sdesc: "A thing."', 'sdesc: "A  double  space"', 'sdesc: unquoted',
    'sdesc: "pkg: redundant"', 'ldesc: "Long', 'text continues', '  indented continues"',
    'ldesc: "one line ldesc"', 'ldesc: "has "embedded" quotes"', 'category: Devel Libs',
    'category: Bogus', 'category: _obsolete', 'requires: foo bar (>= 1)', 'requires:',
    'obsoletes: b a c', 'obsoletes: z, y,x', 'provides: p1, p2', 'conflicts: c1',
    'external-source: other', 'message: id Some message', 'message: onlyid', 'test:', 'test: x',
    'version: 9.9-9', 'epoch: 2', 'disable-check: missing-curr unique-version', 'notes: n',
    'skip:', 'homepage: https://x', 'build-depends: b, a', 'build-depends: z y x',
    'unknown: v', 'nocolon', '# comment', '', '   ', 'sdesc: " leading space"',
    'ldesc: " the extremly consistant thing "', 'keep: 3', 'keep-count: 2',
    'replace-versions: 3-1 1-1 2-1', 'keep-superseded-test:', 'sdesc: "x"\r', 'category: Devel\x0bLibs',
    'ldesc: "unterminated', 'sdesc:"nospace"', ' sdesc: "lead ws"', '\tcategory: Utils',
    'sdesc: "\u00e9t\u00e9 unicode"',
]
res = []
kinds = {'pvr': hint.pvr, 'spvr': hint.spvr, 'override': hint.override, 'none': None}
with tempfile.TemporaryDirectory() as td:
    fn = os.path.join(td, 'x.hint')
    for i in range(2500):
        n = r.randint(0, 8)
        content = '\n'.join(r.choice(lines) for _ in range(n))
        if r.random() < 0.5:
            content += '\n'
        raw = content.encode('utf-8')
        if r.random() < 0.03:
            raw += b'\xff\xfe'
        kname = r.choice(list(kinds))
        strict = r.random() < 0.3
        with open(fn, 'wb') as f:
            f.write(raw)
        try:
            h = hint.hint_file_parse(fn, kinds[kname], strict)
            exc = None
        except Exception as e:  # calm crashes on some inputs
            h = {}
            exc = type(e).__name__
        res.append({
            'content': raw.decode('latin-1'),
            'kind': kname,
            'strict': strict,
            'hints': [[k, v] for k, v in h.items() if k not in ('parse-errors', 'parse-warnings')],
            'errors': h.get('parse-errors', []),
            'warnings': h.get('parse-warnings', []),
            'exception': exc,
        })
with open(os.path.join(out, 'hints.json'), 'w') as f:
    json.dump(res, f, indent=0)

print('ok')
