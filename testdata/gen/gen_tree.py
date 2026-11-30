#!/usr/bin/env python3
"""Generate synthetic Cygwin release areas for differential testing of the
Go mksetupini against calm's Python mksetupini.

usage: gen_tree.py OUTDIR SEED
"""
import gzip
import bz2
import io
import lzma
import os
import random
import sys
import tarfile

import zstandard

COMP = ['xz', 'zst', 'gz', 'bz2']
CATS = ['Base', 'Devel', 'Libs', 'Utils', 'Doc', 'Net', 'Python', 'Text']


def tar_bytes(members):
    bio = io.BytesIO()
    with tarfile.open(fileobj=bio, mode='w', format=tarfile.GNU_FORMAT) as tf:
        for name, data in members:
            ti = tarfile.TarInfo(name)
            ti.size = len(data)
            ti.mtime = 0
            tf.addfile(ti, io.BytesIO(data))
    return bio.getvalue()


def compress(data, c):
    if c == 'xz':
        return lzma.compress(data)
    if c == 'lzma':
        return lzma.compress(data, format=lzma.FORMAT_ALONE)
    if c == 'gz':
        return gzip.compress(data, mtime=0)
    if c == 'bz2':
        return bz2.compress(data)
    if c == 'zst':
        return zstandard.ZstdCompressor().compress(data)
    raise ValueError(c)


class Gen:
    def __init__(self, out, seed):
        self.out = out
        self.r = random.Random(seed)
        self.mtime = 1600000000
        self.names = []
        self.clean = (seed % 2 == 0)

    def write(self, path, data):
        full = os.path.join(self.out, path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, 'wb') as f:
            f.write(data)
        self.mtime += 10
        os.utime(full, (self.mtime, self.mtime))

    def archive(self, empty):
        r = self.r
        if empty:
            data = tar_bytes([])
        else:
            n = r.choice([1, 1, 2, 40])
            data = tar_bytes([('usr/share/doc/f%d' % i, os.urandom(r.choice([5, 300, 3000]))) for i in range(n)])
        c = r.choice(COMP)
        return compress(data, c), c

    def hint(self, d):
        lines = []
        for k, v in d.items():
            lines.append('%s: %s' % (k, v) if v is not None else '%s:' % k)
        return ('\n'.join(lines) + '\n').encode()

    def package(self, arch, name, versions, extra=None, src=True, empty=False, subpkgs=(), srcdir=None):
        r = self.r
        extra = extra or {}
        d = '%s/release/%s' % (arch, name)
        if self.clean:
            sys.path.insert(0, os.environ.get('CALM', '.'))
            from calm.version import SetupVersion
            versions = sorted(versions, key=lambda x: SetupVersion(x.rstrip('*')))
        for v in versions:
            test = v.endswith('*')
            v = v.rstrip('*')
            for pn, pextra in [(name, extra)] + [(s, dict({'external-source': name}, **e)) for s, e in subpkgs]:
                pd = d if pn == name else d + '/' + pn
                tag = ''
                if arch == 'aarch64' or (arch != 'noarch' and r.random() < 0.3):
                    tag = '-' + arch
                if arch == 'noarch' and r.random() < 0.3:
                    tag = '-noarch'
                c, comp = self.archive(empty and pn == name)
                self.write('%s/%s-%s%s.tar.%s' % (pd, pn, v, tag, comp), c)
                h = {'sdesc': '"%s package %s"' % (pn, r.choice(['tool', 'library', 'thing'])),
                     'category': pextra.get('category', r.choice(CATS))}
                if r.random() < 0.6:
                    h['ldesc'] = '"Long description of %s.\nSecond line  with   spaces\n  indented line"' % pn
                for k in ['requires', 'obsoletes', 'provides', 'conflicts', 'external-source', 'message', 'disable-check']:
                    if k in pextra:
                        h[k] = pextra[k]
                if test:
                    h['test'] = None
                self.write('%s/%s-%s%s.hint' % (pd, pn, v, tag), self.hint(h))
            if src:
                sh = {'sdesc': '"%s source"' % name, 'category': 'Devel',
                      'homepage': 'https://example.org/%s' % name}
                if 'build-depends' in extra:
                    sh['build-depends'] = extra['build-depends']
                if test:
                    sh['test'] = None
                sd = d if srcdir is None else '%s/release/%s' % (srcdir, name)
                data, comp = self.archive(False)
                self.write('%s/%s-%s-src.tar.%s' % (sd, name, v, comp), data)
                self.write('%s/%s-%s-src.hint' % (sd, name, v), self.hint(sh))


def main():
    out, seed = sys.argv[1], int(sys.argv[2])
    g = Gen(out, seed)
    r = g.r
    for arch in ['x86_64', 'aarch64']:
        srcflag = (arch == 'x86_64')
        g.package(arch, 'cygwin', ['3.4.1-1', '3.5.0-1', '3.6.0-0.1*'], srcdir='src', src=srcflag, extra={'category': 'Base'},
                  subpkgs=[('cygwin-devel', {'requires': 'cygwin', 'category': 'Devel'}),
                           ('cygwin-debuginfo', {'requires': 'cygwin-debuginfo', 'category': 'Debug'})])
        g.package(arch, 'bash', ['5.2.15-3', '5.2.21-1'], srcdir='src', src=srcflag, extra={'category': 'Base Shells', 'requires': 'cygwin libreadline7 (>= 8.0)'})
        g.package(arch, 'readline', ['8.2-1'], srcdir='src', src=srcflag, extra={'category': 'Libs'},
                  subpkgs=[('libreadline7', {'requires': 'cygwin', 'category': 'Libs'}),
                           ('libreadline-devel', {'requires': 'libreadline7', 'category': 'Devel'})])
        g.package(arch, 'coreutils', ['9.0-1', '9.0-10', '9.0-2', '8.32-1'], srcdir='src', src=srcflag, extra={'category': 'Base Utils', 'requires': 'bash cygwin', 'conflicts': 'busybox'})
        g.package(arch, 'newtool', ['1.0-1', '2.0-1', '2.1-1'], srcdir='src', src=srcflag, extra={'category': 'Utils', 'provides': 'oldtool-compat, nt', 'obsoletes': 'oldtool, ancienttool', 'requires': 'cygwin, bash (>= 5)'})
        g.package(arch, 'oldtool', ['0.9-1'], srcdir='src', extra={'category': '_obsolete', 'requires': 'newtool'}, empty=True, src=False)
        g.package(arch, 'meta', ['1.0-1'], srcdir='src', extra={'category': 'Virtual', 'requires': 'newtool coreutils'}, empty=True, src=False)
        g.package(arch, 'alsoempty', ['1.0-1'], srcdir='src', extra={'category': 'Utils'}, empty=True, src=False)
        g.package(arch, 'libfoo', ['1.2.3-1', '1.10.0-1', '1.10.0a-1', '1.10.0-2'], srcdir='src', src=srcflag, extra={'category': 'Libs'},
                  subpkgs=[('libfoo1', {'external-source': 'libfoo', 'requires': 'cygwin', 'category': 'Libs'}),
                           ('libfoo-devel', {'requires': 'libfoo1', 'category': 'Devel', 'message': 'libfoo-devel Please rebuild your stuff'})],
                  )
        g.package(arch, 'Zeta', ['2-1'], srcdir='src', src=srcflag, extra={'category': 'Text'})
        g.package(arch, 'python39-foo', ['1.0-1', '1.1-1'], srcdir='src', src=srcflag, extra={'category': 'Python', 'requires': 'python39 python2'})
        g.package(arch, 'python39', ['3.9.10-1'], srcdir='src', src=srcflag, extra={'category': 'Python', 'requires': 'cygwin'})
        g.package(arch, 'builder', ['1.0-1'], srcdir='src', src=srcflag, extra={'category': 'Devel', 'build-depends': ('bash, coreutils (>= 9), libreadline-devel' if g.clean else 'cygport gcc-core (>= 11), pkgconf')})
    g.package('noarch', 'docs-common', ['1.0-1', '1.1-1*'], {'category': 'Doc', 'requires': 'coreutils'})
    g.package('noarch', 'perl-Thing', ['0.01-1', '0.02-1'], {'category': 'Perl', 'requires': 'perl5_036'})
    g.package('noarch', '_update-info-dir', ['00001-1'], {'category': 'Base', 'requires': 'bash'})
    g.package('noarch', 'xonly-dep', ['1-1'], {'category': 'Utils', 'requires': 'bash'})
    # an x86_64-only package depended on by noarch -> marked unavailable on aarch64
    g.package('x86_64', 'x86only', ['1.0-1'], {'category': 'Utils'})
    g.package('noarch', 'needs-x86only', ['1.0-1'], {'category': 'Utils', 'requires': 'x86only'})
    # sha512.sum file (one correct, one fake entry)
    d = os.path.join(out, 'x86_64/release/Zeta')
    entries = sorted(f for f in os.listdir(d) if f.endswith(('.xz', '.zst', '.gz', '.bz2')))
    with open(os.path.join(d, 'sha512.sum'), 'w') as f:
        for e in entries[:1]:
            f.write('%s *%s\n' % ('ab' * 64, e))
        f.write('garbage line here\n')
    # override hint
    with open(os.path.join(out, 'x86_64/release/libfoo/override.hint'), 'w') as f:
        f.write('keep-count: 5\nreplace-versions: 0.5-1 0.4-1\ndisable-check: curr-most-recent\n')
    # dotfiles and backups ignored
    with open(os.path.join(out, 'x86_64/release/bash/.ignored'), 'w') as f:
        f.write('x')
    with open(os.path.join(out, 'x86_64/release/bash/bash-5.2.21-1.hint.bak'), 'w') as f:
        f.write('x')
    # epoch on every Zeta hint (binary and source)
    for dd in [os.path.join(out, a, 'release/Zeta') for a in ['x86_64', 'aarch64', 'src']]:
        for fn in os.listdir(dd):
            if fn.endswith('.hint'):
                with open(os.path.join(dd, fn), 'a') as f:
                    f.write('epoch: 1\n')

if __name__ == '__main__':
    main()
