# Small-cap A and U derived from the traced GAUS letters.
# Scale about the baseline, then offset the outline (mitre joins) so stems match G and S,
# and re-open the narrow cut in the A that the offset would otherwise close.
import json, sys, numpy as np
from PIL import Image, ImageDraw
from shapely.geometry import shape, Polygon, MultiPolygon
from shapely import affinity
from shapely.ops import unary_union
from scipy import ndimage as ndi

W, H = 6000, 1792
CAP, STEM = 785.0, 204.0

def load():
    d = json.load(open('/tmp/claude-0/s/420176396200/scratchpad/logo2/dark100.geojson'))
    groups = {'icon': [], 'G': [], 'A': [], 'U': [], 'S': []}
    ranges = {'icon': (300, 1600), 'G': (1850, 2800), 'A': (2820, 3900), 'U': (3905, 4800), 'S': (4850, 5700)}
    for f in d['features']:
        g = shape(f['geometry'])
        cx = g.centroid.x
        for k, (a, b) in ranges.items():
            if a <= cx <= b: groups[k].append(g)
    return {k: unary_union(v) for k, v in groups.items()}

def small_cap(geom, ratio, stem_ratio):
    # solve s*CAP + 2d = ratio*CAP ; s*STEM + 2d = stem_ratio*STEM
    s = (ratio * CAP - stem_ratio * STEM) / (CAP - STEM)
    d = (ratio * CAP - s * CAP) / 2
    minx, miny, maxx, maxy = geom.bounds
    g = affinity.scale(geom.simplify(2.5, preserve_topology=True), s, s, origin=(minx, miny))
    g = g.buffer(d, join_style='mitre', mitre_limit=2.6)
    # keep baseline: buffer pushed the bottom down by d
    g = affinity.translate(g, 0, d)
    return g, s, d

def raster(geoms_with_dx, w=W, h=H):
    im = Image.new('L', (w, h), 255)
    dr = ImageDraw.Draw(im)
    for g, dx in geoms_with_dx:
        polys = [g] if isinstance(g, Polygon) else list(g.geoms)
        for p in polys:
            dr.polygon([(x + dx, h - y) for x, y in p.exterior.coords], fill=0)
            for r in p.interiors:
                dr.polygon([(x + dx, h - y) for x, y in r.coords], fill=255)
    return np.array(im) < 128

def channel_mask(geom, s):
    """The narrow cut between the A's counter and its lower opening, scaled like the letter."""
    minx, miny, maxx, maxy = geom.bounds
    g = affinity.scale(geom.simplify(2.5, preserve_topology=True), s, s, origin=(minx, miny))
    ink = raster([(g, 0)])
    y0, y1 = np.where(ink.any(1))[0][[0, -1]]; x0, x1 = np.where(ink.any(0))[0][[0, -1]]
    sub = ~ink[y0:y1 + 1, x0:x1 + 1]
    dt = ndi.distance_transform_edt(sub)
    r = 11 * s + 2
    lab, n = ndi.label(dt > r)
    sizes = ndi.sum(np.ones_like(lab), lab, range(1, n + 1))
    # the two largest open regions inside the bbox that are not the outside: pick by position
    h, w = sub.shape
    counter = lab[int(h * 0.42), int(w * 0.5)]
    bottom = lab[h - 3, int(w * 0.5)]
    k = int(np.ceil(r)) + 2
    rc = ndi.binary_dilation(lab == counter, iterations=k) & sub
    rb = ndi.binary_dilation(lab == bottom, iterations=k) & sub
    rest = sub & ~ndi.binary_dilation(dt > r, iterations=k)
    rest |= (rc & rb)
    lab2, n2 = ndi.label(rest | (rc & rb))
    keep = np.zeros_like(sub)
    for i in range(1, n2 + 1):
        m = lab2 == i
        touch_c = (ndi.binary_dilation(m, iterations=2) & rc & ~rb).any()
        touch_b = (ndi.binary_dilation(m, iterations=2) & rb & ~rc).any()
        if touch_c and touch_b: keep |= m
    full = np.zeros_like(ink); full[y0:y1 + 1, x0:x1 + 1] = keep
    print('channel px', int(keep.sum()), 'components', n2, 'counter', counter, 'bottom', bottom)
    return full

def reopen(ink, ch, d):
    ys, xs = np.nonzero(ch)
    if len(xs) < 5: return ink
    pts = np.stack([xs, ys], 1).astype(float); c = pts.mean(0)
    u, sv, vt = np.linalg.svd(pts - c); axis = vt[0]
    # extend the cut along its own axis by d+2 on both ends, keep its width
    ext = ch.copy()
    for t in np.linspace(-(d + 4), d + 4, int(2 * (d + 4)) + 1):
        ext |= ndi.shift(ch, (t * axis[1], t * axis[0]), order=0, mode='constant', cval=0)
    return ink & ~ext

if __name__ == '__main__':
    ratio = float(sys.argv[1]); stem_ratio = float(sys.argv[2])
    gaps = [float(x) for x in sys.argv[3].split(',')]  # G->A, A->U, U->S
    out = sys.argv[4]
    L = load()
    A, sA, dA = small_cap(L['A'], ratio, stem_ratio)
    U, sU, dU = small_cap(L['U'], ratio, stem_ratio)
    gx1 = L['G'].bounds[2]
    ax = gx1 + gaps[0] - A.bounds[0]
    ux = (A.bounds[2] + ax) + gaps[1] - U.bounds[0]
    sx = (U.bounds[2] + ux) + gaps[2] - L['S'].bounds[0]
    ink = raster([(L['icon'], 0), (L['G'], 0), (A, ax), (U, ux), (L['S'], sx)])
    chA = channel_mask(L['A'], sA)
    # move channel mask into the placed A frame
    Ab = affinity.scale(L['A'], sA, sA, origin=(L['A'].bounds[0], L['A'].bounds[1]))
    shift_x = ax + (A.bounds[0] - Ab.bounds[0]) - (A.bounds[0] - Ab.bounds[0])  # same origin x
    chA = ndi.shift(chA, (0, ax), order=0)
    ink = reopen(ink, chA, dA)
    right = int(np.ceil(L['S'].bounds[2] + sx))
    np.save(out + '.npy', ink); json.dump({'s': sA, 'd': dA, 'ax': ax, 'ux': ux, 'sx': sx, 'right': right}, open(out + '.json', 'w'))
    Image.fromarray(np.where(ink, 0, 255).astype(np.uint8)).save(out + '.pgm')
    print(json.dumps({'s': round(sA, 4), 'd': round(dA, 1), 'sx': round(sx, 1), 'right': right}))
