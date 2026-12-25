#!/usr/bin/env python3
"""Rigenera lang/font/*.ttf: sottoinsiemi di Noto Sans con i soli segni usati nelle
traduzioni (lang/lingue) e nei nomi del menu Lingua.

Servono fontTools e i pacchetti Ubuntu fonts-noto-core e fonts-noto-cjk. Uso:
    python3 tools/font.py [cartella radice dei pacchetti, predefinita /]
Contengono solo ciò che manca al carattere della libreria grafica (che ha già
latino, greco e cirillico), più lo spazio.
"""
import os, re, sys, tempfile, unicodedata
from fontTools import subset
from fontTools.merge import Merger
from fontTools.pens.cu2quPen import Cu2QuPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont, newTable

here = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
root = sys.argv[1] if len(sys.argv) > 1 else '/'
noto = os.path.join(root, 'usr/share/fonts/truetype/noto/NotoSans%s-%s.ttf')
cjk = os.path.join(root, 'usr/share/fonts/opentype/noto/NotoSansCJK-%s.ttc')
CJK = {'ja': 0, 'ko': 1, 'zh': 2, 'zh-tw': 3}  # indice dentro il file .ttc

src = open(os.path.join(here, 'lang/lang.go'), encoding='utf-8').read()
names = dict(re.findall(r'\{"([a-z-]+)", "([^"]+)"\},', src))
assert len(names) == 38


def text(code):
    p = os.path.join(here, 'lang/lingue', code + '.txt')
    s = names[code]
    if os.path.exists(p):
        for l in open(p, encoding='utf-8'):
            if '\t' in l and l[0] != '#':
                s += l.rstrip('\n').split('\t')[1]
    return s


def own(chars):
    """Toglie ciò che ha già il carattere della libreria grafica e aggiunge i segni
    in cui la composizione può dividere una lettera."""
    chars = set(chars) | set(unicodedata.normalize('NFD', ''.join(chars)))
    if 'ำ' in chars:
        chars |= {'ํ', 'า'}
    return {c for c in map(ord, chars) if c >= 0x530 and not 0x1E00 <= c < 0x2060 and c != 0x2116}


def cut(path, chars, number=-1):
    """Sottoinsieme TrueType con i segni indicati, legature e forme comprese."""
    f = TTFont(path, fontNumber=number)
    chars = chars & set(f.getBestCmap())
    if not chars:
        return None, set()
    o = subset.Options()
    o.layout_features = [x for x in subset.Options._layout_features_default if x not in ('vert', 'vrt2', 'vkna')]
    if number >= 0:
        o.layout_features = []  # ideogrammi: nessuna forma alternativa
    o.hinting = False
    o.notdef_outline = True
    o.name_IDs = [1, 2]
    o.drop_tables += ['VORG', 'vhea', 'vmtx', 'BASE', 'STAT', 'meta', 'DSIG', 'MATH']
    s = subset.Subsetter(o)
    s.populate(unicodes=chars | {0x200c, 0x200d} if number < 0 else chars)
    s.subset(f)
    if 'CFF ' in f:
        to_glyf(f)
    return f, chars


def to_glyf(f):
    """Curve cubiche (CFF) -> quadratiche, per poter unire i file."""
    gs, order = f.getGlyphSet(), f.getGlyphOrder()
    out = {}
    for n in order:
        pen = TTGlyphPen(None)
        gs[n].draw(Cu2QuPen(pen, 1.0, reverse_direction=True))
        out[n] = pen.glyph()
    f['loca'] = newTable('loca')
    f['glyf'] = g = newTable('glyf')
    g.glyphOrder, g.glyphs = order, out
    hm = f['hmtx']
    for n in order:
        out[n].recalcBounds(g)
        hm[n] = (hm[n][0], getattr(out[n], 'xMin', 0))
    del f['CFF ']
    m = f['maxp']
    m.tableVersion = 0x00010000
    for a in ('maxZones maxTwilightPoints maxStorage maxFunctionDefs maxInstructionDefs maxStackElements '
              'maxSizeOfInstructions maxComponentElements maxPoints maxContours maxCompositePoints '
              'maxCompositeContours maxComponentDepth').split():
        setattr(m, a, 1 if a == 'maxZones' else 0)
    f.sfntVersion = '\x00\x01\x00\x00'


def build(name, weight, order):
    done, parts = set(), []
    for path, chars, number in order:
        f, got = cut(path, own(chars) - done, number)
        if f:
            done |= got
            parts.append(f)
    # lo spazio viene dal Noto Sans latino, uguale a quello della libreria grafica
    lat, _ = cut(noto.replace('%s-', '-', 1) % weight, {32})
    parts.insert(0, lat)
    with tempfile.TemporaryDirectory() as d:
        paths = []
        for i, f in enumerate(parts):
            assert f['head'].unitsPerEm == 1000
            for t in ('vhea', 'vmtx', 'VORG'):
                if t in f:
                    del f[t]
            p = os.path.join(d, '%d.ttf' % i)
            f.save(p)
            paths.append(p)
        m = Merger().merge(paths)
    # stesse misure di riga del Noto Sans latino
    m['hhea'].ascent, m['hhea'].descent, m['hhea'].lineGap = 1069, -293, 0
    o = m['OS/2']
    o.sTypoAscender, o.sTypoDescender, o.sTypoLineGap = 1069, -293, 0
    o.usWinAscent, o.usWinDescent = 1069, 293
    for r in m['name'].names:
        if r.nameID == 1:
            r.string = 'WavPTT lingue ' + name
    miss = set().union(*(own(c) for _, c, _ in order)) - set(m.getBestCmap())
    assert not miss, [chr(x) for x in miss]
    out = os.path.join(here, 'lang/font', name + ('-b' if weight == 'Bold' else '') + '.ttf')
    m.save(out)
    print(out, os.path.getsize(out), len(done))


for weight in ('Regular', 'Bold'):
    scripts = lambda full: [
        (noto % ('Arabic', weight), text('ar') + text('ur') if full else names['ar'] + names['ur'], -1),
        (noto % ('Hebrew', weight), text('he') if full else names['he'], -1),
        (noto % ('Devanagari', weight), text('hi') if full else names['hi'], -1),
        (noto % ('Bengali', weight), text('bn') if full else names['bn'], -1),
        (noto % ('Thai', weight), text('th') if full else names['th'], -1)]
    menu = lambda skip: [(cjk % weight, names[c], i) for c, i in CJK.items() if c != skip]
    build('base', weight, scripts(True) + menu(None))
    for c, i in CJK.items():
        build(c, weight, [(cjk % weight, text(c), i)] + scripts(False) + menu(c))
