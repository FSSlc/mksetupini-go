#!/usr/bin/env python3
"""Create archives exercising tarfile_is_empty and record calm's verdicts."""
import bz2, gzip, io, json, logging, lzma, os, sys, tarfile
import zstandard
sys.path.insert(0, os.environ['CALM'])
from calm import package  # noqa

out = sys.argv[1]
os.makedirs(out, exist_ok=True)


class H(logging.Handler):
    def __init__(self):
        super().__init__()
        self.msgs = []

    def emit(self, rec):
        self.msgs.append(rec.getMessage())


def tarb(members, fmt=tarfile.GNU_FORMAT):
    bio = io.BytesIO()
    with tarfile.open(fileobj=bio, mode='w', format=fmt) as tf:
        for name, data in members:
            ti = tarfile.TarInfo(name)
            ti.size = len(data)
            tf.addfile(ti, io.BytesIO(data))
    return bio.getvalue()


comp = {
    'xz': lzma.compress, 'gz': lambda d: gzip.compress(d, mtime=0), 'bz2': bz2.compress,
    'zst': lambda d: zstandard.ZstdCompressor().compress(d),
    'lzma': lambda d: lzma.compress(d, format=lzma.FORMAT_ALONE),
}
payloads = {
    'empty': tarb([]),
    'one': tarb([('a', b'hello')]),
    'dir': tarb([('d/', b'')]),
    'zero512': b'\0' * 512,
    'nothing': b'',
    'garbage': b'this is not a tar file at all' * 20,
    'short': b'x' * 100,
}
cases = []
for pn, p in payloads.items():
    for ext, f in comp.items():
        cases.append(('%s.tar.%s' % (pn, ext), f(p)))
    cases.append(('%s-plain.tar.xz' % pn, p))  # wrong extension, plain data
cases.append(('tiny.tar.xz', b'\xfd7zXZ\0'))
cases.append(('big.tar.xz', b'x' * 2000))
cases.append(('mismatch.tar.gz', lzma.compress(tarb([('a', b'x')]))))
cases.append(('mismatch2.tar.zst', gzip.compress(tarb([('a', b'x')]))))
cases.append(('trunc.tar.gz', gzip.compress(tarb([('a', b'x' * 100)]))[:40]))

h = H()
logging.getLogger().addHandler(h)
logging.getLogger().setLevel(logging.ERROR)
res = []
for name, data in cases:
    fn = os.path.join(out, name)
    with open(fn, 'wb') as f:
        f.write(data)
    h.msgs = []
    e = package.tarfile_is_empty(fn)
    res.append({'file': name, 'size': len(data), 'empty': e,
                'log': [m.replace(fn, '<FILE>') for m in h.msgs]})
with open(os.path.join(out, 'cases.json'), 'w') as f:
    json.dump(res, f, indent=1)
print(len(res))
