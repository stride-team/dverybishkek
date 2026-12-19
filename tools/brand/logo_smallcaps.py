import json, sys, numpy as np
from PIL import Image
from shapely.geometry import LineString
from shapely import affinity
from scipy import ndimage as ndi
sys.path.insert(0, '.')
from logo_smallcaps_base import load, raster, W, H, CAP, STEM

def slit_axis():
    """The A's diagonal cut, measured by row scans of the source bitmap (dark.pbm):
    centre x = 337.5 at row 1120 and 276.5 at row 1240 (letter starts at column 2843),
    horizontal gap 28 px -> ~25 px across the cut. It runs from the counter (row ~1100)
    to the tip of the sliver (row ~1262)."""
    c0 = 2843
    def x_at(r): return 337.5 - (r - 1120) * (61 / 120)
    p0 = np.array([c0 + x_at(1262), H - 1262.0])
    p1 = np.array([c0 + x_at(1100), H - 1100.0])
    return p0, p1, 25.0, 0

def small_cap(geom, ratio, stem_ratio):
    s = (ratio * CAP - stem_ratio * STEM) / (CAP - STEM)
    d = (ratio * CAP - s * CAP) / 2
    minx, miny = geom.bounds[0], geom.bounds[1]
    g = affinity.scale(geom.simplify(2.5, preserve_topology=True), s, s, origin=(minx, miny))
    g = g.buffer(d, join_style='mitre', mitre_limit=2.6)
    g = affinity.translate(g, 0, d)
    return g, s, d, (minx, miny)

if __name__ == '__main__':
    ratio, stem_ratio = float(sys.argv[1]), float(sys.argv[2])
    gaps = [float(x) for x in sys.argv[3].split(',')]
    out = sys.argv[4]
    slit_keep = float(sys.argv[5]) if len(sys.argv) > 5 else 1.0  # slit width relative to the scaled original
    L = load()
    A, s, d, (ox, oy) = small_cap(L['A'], ratio, stem_ratio)
    U, _, _, _ = small_cap(L['U'], ratio, stem_ratio)
    p0, p1, wid, npx = slit_axis()
    def tr(p): return (ox + (p[0] - ox) * s, oy + (p[1] - oy) * s + d)
    q0, q1 = np.array(tr(p0)), np.array(tr(p1))
    u = (q1 - q0) / np.linalg.norm(q1 - q0)
    ext = 3.2 * d
    n = np.array([u[1], -u[0]])  # normal pointing toward the sliver
    wb = max(wid * s * slit_keep, 6)
    # left edge of the cut sits on the leg's offset inner edge, so that edge stays one straight line
    shift = n * (d - wid * s / 2 + wb / 2)
    band = LineString([q0 - u * ext + shift, q1 + u * ext + shift]).buffer(wb / 2, cap_style='flat')
    A = A.difference(band)
    gx1 = L['G'].bounds[2]
    ax = gx1 + gaps[0] - A.bounds[0]
    ux = A.bounds[2] + ax + gaps[1] - U.bounds[0]
    sx = U.bounds[2] + ux + gaps[2] - L['S'].bounds[0]
    parts = {'icon': (L['icon'], 0), 'G': (L['G'], 0), 'A': (A, ax), 'U': (U, ux), 'S': (L['S'], sx)}
    ink = raster(list(parts.values()))
    right = float(L['S'].bounds[2] + sx)
    np.save(out + '.npy', ink)
    Image.fromarray(np.where(ink, 0, 255).astype(np.uint8)).save(out + '.pgm')
    # A+U only, for tracing
    Image.fromarray(np.where(raster([parts['A'], parts['U']]), 0, 255).astype(np.uint8)).save(out + '_AU.pgm')
    meta = {'s': s, 'd': d, 'slit_w_src': wid, 'slit_px': npx, 'ax': ax, 'ux': ux, 'sx': sx, 'right': right,
            'A': [round(v, 1) for v in A.bounds], 'U': [round(v, 1) for v in U.bounds]}
    json.dump(meta, open(out + '.json', 'w'))
    print(json.dumps({k: (round(v, 2) if isinstance(v, float) else v) for k, v in meta.items()}))
