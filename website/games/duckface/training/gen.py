"""Collage recipes for every class. Everything is built from torn scraps like the game's own,
then rasterised by raster.c, the twin of Judge.rasterise."""
import colorsys
import ctypes
import os
import sys
import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
LIB = ctypes.CDLL(os.path.join(HERE, "raster.so"))
CLASSES = ["duck", "teapot", "fish", "cat", "rabbit", "boot", "snail", "flower", "boat", "face", "mess"]
PI = np.pi
RNG = np.random.default_rng(0)


def U(a, b):
    return a + (b - a) * RNG.random()


def P(p):
    return RNG.random() < p


def pick(*xs):
    return xs[int(RNG.integers(len(xs)))]


# ---------------------------------------------------------------- shapes (unit polygons)

def tear(v, amount):
    """Subdivide each edge and jitter, so nothing is a perfect primitive."""
    v = np.asarray(v, float)
    nxt = np.roll(v, -1, 0)
    n = max(1, int(36 / len(v)))
    t = (np.arange(n) / n)[None, :, None]
    out = (v[:, None, :] * (1 - t) + nxt[:, None, :] * t).reshape(-1, 2)
    size = np.ptp(v, axis=0).min()
    return out + RNG.normal(0, amount * size, out.shape)


def shape(kind, w, h):
    """A torn polygon about w across and h tall, centred. Points toward +x where it has a point."""
    if kind == "oval":
        a = np.linspace(0, 2 * PI, 22, endpoint=False)
        v = np.stack([np.cos(a) * w / 2, np.sin(a) * h / 2], 1)
    elif kind == "blob":
        a = np.linspace(0, 2 * PI, 22, endpoint=False)
        r = 1 + U(0, .13) * np.cos(2 * a + U(0, 6)) + U(0, .12) * np.cos(3 * a + U(0, 6))
        v = np.stack([np.cos(a) * r * w / 2, np.sin(a) * r * h / 2], 1)
    elif kind in ("moonup", "moondown"):  # moonup: dome, flat underneath
        a = np.linspace(PI, 2 * PI, 14)
        v = np.stack([np.cos(a) * w / 2, np.sin(a) * h + h / 2], 1)
        if kind == "moondown":
            v[:, 1] = -v[:, 1]
    elif kind == "tri":  # apex to +x
        v = [[w / 2, U(-.2, .2) * h], [-w / 2, -h / 2], [-w / 2 + U(-.1, .1) * w, h / 2]]
    elif kind == "quad":
        v = np.array([[-.5, -.5], [.5, -.5], [.5, .5], [-.5, .5]]) * [w, h]
        v = v + RNG.uniform(-.14, .14, (4, 2)) * [w, h]
    elif kind == "taper":  # narrower toward +x
        t = U(.2, .7)
        v = [[-w / 2, -h / 2], [w / 2, -h * t / 2], [w / 2, h * t / 2], [-w / 2, h / 2]]
    elif kind == "strip":
        v = [[-w / 2, -h / 2], [w / 2, -h / 2 * U(.7, 1.2)], [w / 2, h / 2 * U(.7, 1.2)], [-w / 2, h / 2]]
    elif kind == "leaf":
        t = np.linspace(-1, 1, 12)
        top = np.stack([t * w / 2, -(1 - t ** 2) * h / 2], 1)
        v = np.concatenate([top, top[::-1][1:-1] * [1, -1]])
    elif kind == "drop":  # round at -x, pointed at +x
        a = np.linspace(0, 2 * PI, 22, endpoint=False)
        v = np.stack([np.cos(a) * w / 2, np.sin(a) * h / 2 * np.abs(np.sin(a / 2)) ** U(.3, .9)], 1)
    elif kind == "disc":
        a = np.linspace(0, 2 * PI, 16, endpoint=False)
        return np.stack([np.cos(a) * w / 2, np.sin(a) * h / 2], 1)
    else:
        raise ValueError(kind)
    return tear(v, U(.004, .03))


# ---------------------------------------------------------------- colours

def rgb(h, s, v):
    return np.array(colorsys.hsv_to_rgb(h % 1, min(max(s, 0), 1), min(max(v, 0), 1))) * 255


def anycol():
    r = RNG.random()
    if r < .10:
        return rgb(U(0, 1), U(0, .12), U(.82, 1))      # white, cream
    if r < .15:
        return rgb(U(0, 1), U(0, .2), U(.08, .3))      # near black
    if r < .25:
        return rgb(U(.04, .11), U(.3, .75), U(.35, .75))  # brown, kraft
    if r < .45:
        return rgb(U(0, 1), U(.15, .45), U(.4, .8))    # dull
    return rgb(U(0, 1), U(.45, .95), U(.55, 1))


def yellow():
    return rgb(U(.11, .16), U(.55, .95), U(.8, 1))


def orange():
    return rgb(U(.04, .1), U(.7, 1), U(.8, 1))


def dist(a, b):
    return float(np.abs(a - b).sum())


def unlike(c, gen=anycol, least=90):
    for _ in range(12):
        d = gen()
        if dist(c, d) >= least:
            return d
    return rgb(U(0, 1), U(.5, 1), .2 if c.mean() > 120 else .95)


def duck_palette():
    """body, head, beak, wing"""
    r = RNG.random()
    if r < .22:
        body = head = yellow()
        if P(.4):
            head = yellow()
    elif r < .30:
        body = head = orange()
    elif r < .40:
        body = head = rgb(U(0, 1), U(0, .1), U(.85, 1))
    elif r < .48:
        body = rgb(U(.04, .11), U(.35, .7), U(.4, .75))
        head = rgb(U(.33, .45), U(.6, .9), U(.3, .65)) if P(.6) else body
    elif r < .72:
        body = head = anycol()
    elif r < .86:
        body, head = anycol(), anycol()
    else:
        body = yellow() if P(.5) else anycol()
        head = yellow()
    if dist(head, rgb(.08, .9, .95)) < 90 or P(.15):
        beak = unlike(head)
    else:
        beak = orange() if P(.75) else (yellow() if P(.4) else unlike(head))
    if dist(beak, head) < 70:
        beak = unlike(head)
    wing = body * U(.7, .9) if P(.5) else anycol()
    return body, head, beak, wing


def eyecol(head):
    if P(.75) and head.mean() > 70:
        return rgb(U(0, 1), U(0, .5), U(0, .25))
    return unlike(head, lambda: rgb(U(0, 1), U(0, .2), U(.85, 1)) if P(.6) else anycol(), 150)


# ---------------------------------------------------------------- composing

def item(poly, x, y, col, ang=0.0, flip=False):
    c, s = np.cos(ang), np.sin(ang)
    p = poly * [-1, 1] if flip else poly
    return [p @ np.array([[c, s], [-s, c]]) + [x, y], col]


def part(kind, w, h, x, y, col, ang=0.0, c=0.0, unit=1.0, flip=False):
    """item with clumsiness c: wander in place, size and angle"""
    j = c * unit
    k = np.exp(RNG.normal(0, .09 * c))
    return item(shape(kind, w * k, h * k), x + RNG.normal(0, .045 * j), y + RNG.normal(0, .045 * j),
                col, ang + RNG.normal(0, .16 * c), flip)


def deg(a):
    return a * PI / 180


def eye(x, y, d, head, c=0.0):
    ec = eyecol(head)
    out = [part(pick("disc", "disc", "disc", "blob", "quad"), d, d * U(.85, 1.15), x, y, ec, U(0, 6), c, .5)]
    if P(.08):
        out.append(item(shape("disc", d * .45, d * .45), x + d * .1, y, unlike(ec, least=150)))
    return out


def beak_parts(x, y, L, H, d, col, c, head):
    """a beak whose root is near (x, y), sticking out in direction d (+1 right)"""
    k = pick("tri", "tri", "tri", "leaf", "leaf", "strip", "taper", "drop", "oval", "quad", "moonup")
    h = H * (.6 if k == "strip" else 1)
    ang = d * deg(U(-14, 24))
    cx, cy = x + d * L * .5 * np.cos(ang), y + L * .5 * np.sin(abs(ang)) * np.sign(ang * d)
    if P(.07):  # open beak
        return [part("tri", L, h * .6, cx, cy - h * .28, col, -d * deg(12), c, .5, d < 0),
                part("tri", L * .85, h * .55, cx, cy + h * .28, col, d * deg(18), c, .5, d < 0)]
    return [part(k, L, h, cx, cy, col, ang, c, .6, d < 0)]


def side_duck(c, want=None):
    """side on, facing right; body width 1"""
    body_c, head_c, beak_c, wing_c = duck_palette()
    pose = pick("stand", "stand", "swim", "sit", "plain", "plain", "plain", "back", "down", "down", "up", "neck")
    H = U(.4, .74)
    if pose == "sit":
        H = U(.36, .56)
    bk = pick("oval", "oval", "oval", "blob", "blob", "moondown", "moonup", "drop", "leaf", "quad", "tri")
    bh = H * (.72 if bk.startswith("moon") else 1) * (1.15 if bk in ("tri", "quad") else 1)
    tilt = deg(U(-14, 6))
    fl = bk in ("drop",)  # a teardrop body points its tip backwards
    body = part(bk, 1.0, bh, 0, 0, body_c, tilt, c, .7, fl or (bk == "tri"))
    if pose == "down":
        tilt = deg(U(-4, 24))
        body = part(bk, 1.0, bh, 0, 0, body_c, tilt, c, .7, fl or (bk == "tri"))
    D = U(.32, .6)
    d = 1
    hx = U(.2, .5)
    hy = -bh / 2 - U(-.1, .4) * D
    neck = []
    if pose == "back":
        d = -1
        hx = U(.05, .36)
    elif pose == "down":
        hx = U(.5, .68)
        hy = U(-.2, .3)
    elif pose in ("neck", "up") and (pose == "neck" or P(.5)):
        hy = -bh / 2 - U(.45, .9) * D
        hx = U(.32, .55)
        nx, ny = .27, -bh * .2
        ang = np.arctan2(hy - ny, hx - nx)
        ln = np.hypot(hx - nx, hy - ny)
        neck = [part(pick("strip", "quad", "taper", "leaf", "oval"), ln * 1.12, D * U(.3, .6), (nx + hx) / 2,
                     (ny + hy) / 2, head_c if P(.7) else body_c, ang, c * .4, .5)]
    elif pose == "up":
        hy = -bh / 2 - U(.15, .45) * D
    hk = pick("oval", "oval", "disc", "blob", "blob", "quad", "moonup", "moondown", "drop")
    hw, hh = D * U(.9, 1.18), D * U(.85, 1.1)
    if hk.startswith("moon"):
        hh *= .78
    headp = part(hk, hw, hh, hx, hy, head_c, deg(U(-12, 12)), c, .6, hk == "drop" and d > 0)
    L = D * U(.36, .85)
    BH = L * U(.34, .75)
    by = hy + U(-.04, .24) * D
    root = hx + d * D * U(.36, .53)
    beak = beak_parts(root, by, L, BH, d, beak_c, c, head_c)
    eyes = eye(hx + d * D * U(-.04, .24), hy - D * U(.0, .23), D * U(.12, .3), head_c, c) if P(.86) else []
    extras_under, extras_over = [], []
    if pose == "down":  # the bill dips toward the food
        a = deg(U(0, 45))
        turn = np.array([[np.cos(a), np.sin(a)], [-np.sin(a), np.cos(a)]])
        for it in beak + eyes:
            it[0] = (it[0] - [hx, hy]) @ turn + [hx, hy]
    if P(.16) and not neck:  # not quite touching: the whole head drifts off the body, sometimes the bill too
        away = np.array([hx, hy - .05])
        away = away / np.linalg.norm(away) * U(.03, .22)
        for it in [headp] + beak + eyes:
            it[0] = it[0] + away
        if P(.3):
            for it in beak:
                it[0] = it[0] + [d * U(.01, .06), 0]
    if P(.42):
        tl = U(.2, .44)
        extras_under.append(part(pick("tri", "tri", "leaf", "moonup"), tl, tl * U(.45, .85), -.5 - tl * U(-.05, .25),
                                 -bh * U(.0, .4), body_c if P(.55) else wing_c, deg(U(10, 45)), c, .6, True))
    if P(.36):
        wl = U(.34, .66)
        extras_over.append(part(pick("leaf", "leaf", "tri", "moondown", "oval", "drop"), wl, min(wl * U(.35, .65), bh * .72),
                                U(-.18, .1), U(-.05, .12) * bh, unlike(body_c, lambda: wing_c, 40), deg(U(-12, 24)), c, .6, P(.5)))
    if pose == "stand" or (pose in ("plain", "up", "back") and P(.2)):
        lc = beak_c if P(.65) else anycol()
        ll = U(.14, .36)
        lw = U(.04, .09)
        xs = [U(-.2, .0), U(.08, .24)]
        if P(.2):
            xs = [U(-.1, .15)]
        for lx in xs:
            a = deg(90 + U(-20, 20))
            extras_under.append(part("strip", ll + bh * .2, lw, lx, bh / 2 + ll / 2 - bh * .08, lc, a, c * .5, .5))
            if P(.6):
                extras_over.append(part(pick("tri", "moonup", "strip"), U(.1, .2), U(.05, .1), lx + U(.02, .08),
                                        bh / 2 + ll - .02, lc, 0, c * .5, .5))
    if pose == "swim" or P(.04):
        blue = rgb(U(.5, .66), U(.35, .9), U(.45, 1)) if P(.85) else anycol()
        for i in range(pick(1, 1, 2, 3)):
            ww = U(.55, 1.4)
            extras_over.append(part(pick("strip", "strip", "leaf", "quad"), ww, U(.06, .17), U(-.25, .25) + (i - 1) * .12,
                                    bh * U(.38, .62) + i * .09, blue, deg(U(-6, 6)), c * .4, .4))
    head_group = [headp]
    if P(.12):
        head_group = beak + [headp]
        beak = []
    items = extras_under + [body] + neck + head_group + beak + eyes + extras_over
    if P(.05):
        items = extras_under + neck + head_group + beak + eyes + [body] + extras_over if hy < -bh / 2 - .2 * D else items
    if P(.05):  # spare bit lying about
        items.append(part(pick("disc", "tri", "strip"), .1, .08, U(-.7, .7), U(.3, .6), anycol(), U(0, 6)))
    if P(.07):  # hat or tuft
        items.append(part(pick("tri", "moonup", "leaf"), D * U(.25, .6), D * U(.15, .4), hx, hy - D * .55, anycol(), U(-.5, .5), c, .5))
    return items


def front_duck(c):
    body_c, head_c, beak_c, _ = duck_palette()
    w = 1.0
    h = U(.82, 1.15)
    hk = pick("oval", "disc", "blob", "blob", "oval", "quad", "moonup")
    items = []
    if P(.25):
        bw = U(1.0, 1.7)
        items.append(part(pick("oval", "blob", "moonup", "quad"), bw, bw * U(.45, .7), 0, h * U(.6, .8), body_c, 0, c, .7))
    items.append(part(hk, w, h * (.85 if hk == "moonup" else 1), 0, 0, head_c, deg(U(-8, 8)), c * .6, .7))
    if P(.2):
        for i in range(pick(1, 2, 3)):
            items.append(part(pick("leaf", "tri", "drop"), U(.16, .34), U(.07, .13), U(-.12, .12), -h * U(.5, .6), head_c,
                              deg(U(-120, -60)), c, .5))
    bw, bh = U(.44, .9), U(.17, .42)
    by = h * U(.08, .3)
    bk = pick("oval", "oval", "oval", "leaf", "quad", "moondown", "moonup", "blob", "strip", "taper")
    if bk == "strip":
        bh = U(.15, .24)
    if P(.2):  # upper and lower mandible
        items.append(part(pick("oval", "moondown", "quad"), bw * U(.65, .85), bh * .7, 0, by + bh * .5, beak_c * U(.75, .95), 0, c * .6, .5))
    ang = deg(U(-7, 7))
    items.append(part(bk, bw, bh, 0, by, beak_c, ang, c * .7, .6, bk == "taper" and P(.5)))
    ex, ey, ed = U(.14, .27), -h * U(.1, .27), U(.09, .2)
    white = P(.2)
    for sx in (-1, 1):
        jx, jy = sx * ex + RNG.normal(0, .02 * c), ey + RNG.normal(0, .02 * c)
        if white:
            items.append(item(shape("disc", ed * 1.6, ed * 1.6), jx, jy, rgb(0, 0, .96)))
        items += eye(jx, jy, ed, head_c, c)
    if P(.15):
        for sx in (-1, 1):
            items.append(item(shape("disc", .04, .03), sx * .07, by - bh * .2, beak_c * .5))
    return items


def duck(c):
    return front_duck(c) if P(.17) else side_duck(c)


# ---------------------------------------------------------------- other things

def col():
    """non-ducks borrow duck colours often, so colour alone decides nothing"""
    r = RNG.random()
    return yellow() if r < .17 else orange() if r < .24 else anycol()


def teapot(c):
    body = col()
    trim = body if P(.6) else col()
    h = U(.6, .9)
    bk = pick("oval", "oval", "blob", "disc", "moonup", "quad")
    items = []
    lid, handle = True, True
    r = RNG.random()
    if r < .1:
        lid = False
    elif r < .2:
        handle = False
    sl = U(.35, .6)
    a = deg(U(28, 62))
    sx, sy = .38 + np.cos(a) * sl * .5, U(-.02, .2) - np.sin(a) * sl * .5
    items.append(part(pick("taper", "taper", "strip", "tri", "leaf"), sl, U(.1, .24), sx, sy, trim, -a, c, .6))
    if handle:
        k = RNG.random()
        if k < .55:
            top, bot, out = -h * U(.18, .3), h * U(.15, .28), -U(.68, .82)
            for p, q in (((-.4, top), (out, top * .8)), ((out, top * .8), (out, bot * .8)), ((out, bot * .8), (-.4, bot))):
                dx, dy = q[0] - p[0], q[1] - p[1]
                items.append(part("strip", np.hypot(dx, dy) + .07, U(.07, .11), (p[0] + q[0]) / 2, (p[1] + q[1]) / 2, trim,
                                  np.arctan2(dy, dx), c * .5, .5))
        else:
            d = U(.36, .55)
            items.append(part(pick("oval", "disc", "moonup"), d * .8, d, -.54, 0, trim, 0, c, .6))
            if P(.7):
                items.append(item(shape("oval", d * .4, d * .55), -.56, 0, np.array([110., 118, 112])))
    items.append(part(bk, 1.0, h, 0, 0, body, 0, c, .6))
    if lid:
        lw = U(.38, .65)
        ly = -h / 2 - .03 + (h * .08 if bk == "moonup" else 0)
        items.append(part(pick("moonup", "moonup", "oval"), lw, U(.11, .2), 0, ly, col() if P(.5) else trim, 0, c, .6))
        items.append(part(pick("disc", "disc", "tri", "blob"), U(.1, .18), U(.1, .16), 0, ly - .13, col(), 0, c, .5))
    if P(.3):
        items.append(part("strip", .8, .1, 0, U(-.05, .12), col(), 0, c, .5))
    if P(.25):
        items.append(part("strip", U(.4, .7), .08, 0, h / 2 + .02, trim, 0, c, .5))
    return items


def fish(c):
    body = col()
    fin = body if P(.4) else col()
    h = U(.36, .7)
    bk = pick("oval", "oval", "leaf", "blob", "drop", "moonup", "quad")
    items = []
    tl, th = U(.26, .5), U(.3, .66)
    items.append(part("tri", tl, th, -.5 - tl * U(.2, .42), 0, fin, 0, c, .6))
    if P(.55):
        items.append(part(pick("tri", "leaf", "moonup"), U(.2, .4), U(.13, .26), U(-.15, .1), -h * .55, fin, deg(U(-40, 10)), c, .6))
    items.append(part(bk, 1.0, h, 0, 0, body, deg(U(-6, 6)), c * .6, .6, bk == "drop"))
    if P(.4):
        items.append(part(pick("tri", "leaf"), U(.18, .3), U(.1, .18), U(-.05, .2), h * U(.05, .25), col(), deg(U(100, 160)), c, .5))
    if P(.25):
        for i in range(pick(2, 3, 4)):
            items.append(part("strip", h * .6, .045, -.25 + i * .14, 0, fin, PI / 2, c, .5))
    items += eye(U(.2, .36), -h * U(.05, .2), U(.09, .17), body, c)
    if P(.35):
        items.append(part("strip", U(.1, .18), .04, .42, h * .12, unlike(body), deg(U(-20, 20)), c, .4))
    if P(.2):
        for i in range(pick(1, 2, 3)):
            d = U(.05, .12)
            items.append(item(shape("disc", d, d), .66 + i * .06, -h * .4 - i * .14, rgb(U(.5, .62), U(.1, .5), 1)))
    return items


def cat(c):
    fur = col()
    h = U(.78, 1.0)
    items = []
    if P(.4):
        bw, bh = U(.8, 1.2), U(.8, 1.2)
        if P(.65):
            items.append(part(pick("strip", "leaf"), U(.6, 1.0), U(.1, .18), bw * .55, h * .5 + bh * .4, fur, deg(U(-70, -10)), c, .7))
        items.append(part(pick("oval", "blob", "moonup", "drop"), bw, bh, U(-.15, .15), h * .45 + bh * .4, fur, 0, c, .7))
    eh, ew = U(.28, .5), U(.26, .42)
    for sx in (-1, 1):
        items.append(part("tri", eh, ew, sx * U(.27, .38), -h * .46 - eh * .18, fur, -PI / 2 + sx * deg(U(8, 38)), c, .6))
    items.append(part(pick("oval", "disc", "blob", "blob", "quad", "moonup"), 1.0, h, 0, 0, fur, 0, c * .5, .6))
    for sx in (-1, 1):
        items += eye(sx * U(.17, .26), -h * U(.05, .18), U(.1, .18), fur, c)
    nose = orange() if P(.45) else unlike(fur)
    ny = h * U(.07, .17)
    items.append(part(pick("tri", "tri", "disc", "blob"), U(.1, .2), U(.09, .18), 0, ny, nose, PI / 2, c * .6, .4))
    if P(.75):
        wc = unlike(fur)
        for sx in (-1, 1):
            for i in range(pick(1, 2, 3)):
                items.append(part("strip", U(.36, .62), U(.025, .05), sx * U(.34, .48), ny + .02 + (i - 1) * .1, wc,
                                  sx * (i - 1) * .24, c * .6, .5))
    if P(.3):
        items.append(part(pick("moonup", "strip"), U(.14, .3), .07, 0, ny + .17, unlike(fur), 0, c, .4))
    return items


def rabbit(c):
    fur = col()
    inner = col()
    items = []
    el, ew = U(.6, 1.0), U(.17, .32)
    k = pick("leaf", "leaf", "oval", "strip", "drop", "taper")
    if P(.65):  # front
        h = U(.75, 1.0)
        if P(.3):
            items.append(part(pick("oval", "blob", "moonup"), 1.1, .9, 0, h * .85, fur, 0, c, .7))
        for sx in (-1, 1):
            a = -PI / 2 + sx * deg(U(0, 28))
            x, y = sx * U(.17, .28), -h * .4 - el * .4
            items.append(part(k, el, ew, x, y, fur, a, c, .6))
            if P(.45):
                items.append(part(k, el * .65, ew * .45, x, y, inner, a, c, .4))
        items.append(part(pick("oval", "disc", "blob"), .9, h, 0, 0, fur, 0, c * .5, .6))
        for sx in (-1, 1):
            items += eye(sx * U(.15, .23), -h * U(.05, .18), U(.09, .15), fur, c)
        items.append(part(pick("tri", "disc"), .12, .11, 0, h * .12, unlike(fur), PI / 2, c, .4))
        if P(.35):
            for sx in (-1, 1):
                items.append(item(shape("quad", .09, .14), sx * .05, h * .3, rgb(0, 0, .98)))
    else:  # side
        items.append(part(pick("oval", "blob", "moonup"), 1.15, U(.7, .85), -.3, .4, fur, deg(U(-20, 5)), c, .7))
        if P(.7):
            d = U(.22, .36)
            items.append(part(pick("disc", "blob"), d, d, -.9, U(.2, .45), rgb(0, 0, .96) if P(.6) else col(), 0, c, .6))
        for i in range(2):
            items.append(part(k, el, ew, .2 + i * U(.1, .22), -.35 - el * .36, fur, -PI / 2 + deg(U(-35, 10)), c, .6))
        items.append(part(pick("oval", "disc", "blob"), .66, .6, .34, -.12, fur, 0, c * .6, .6))
        items += eye(.46, -.18, U(.09, .13), fur, c)
        if P(.5):
            items.append(part("strip", .4, .1, .05, .76, fur, 0, c, .5))
    return items


def boot(c):
    leather = col()
    trim = leather * U(.6, .85) if P(.5) else col()
    sh, sw = U(.7, 1.15), U(.4, .62)
    fl, fh = U(.75, 1.05), U(.3, .46)
    items = [part(pick("quad", "strip", "taper"), sh, sw, 0, -sh / 2, leather, -PI / 2 + deg(U(-7, 7)), c * .6, .6)]
    items.append(part(pick("moonup", "moonup", "oval", "quad", "blob"), fl, fh, fl / 2 - sw / 2, fh * .1, leather, 0, c, .7))
    if P(.75):
        items.append(part("strip", fl * U(.95, 1.1), U(.07, .13), fl / 2 - sw / 2, fh * .1 + fh / 2 + .02, trim, 0, c * .5, .5))
    if P(.25):
        items.append(part("quad", .2, .18, -sw * .3, fh * .1 + fh / 2 + .11, trim, 0, c, .5))
    if P(.55):
        items.append(part("strip", sw * U(1.05, 1.25), U(.1, .18), 0, -sh, trim, 0, c, .5))
    r = RNG.random()
    if r < .35:
        for i in range(pick(2, 3, 4)):
            d = U(.07, .13)
            items += [item(shape("disc", d, d), U(.0, .1), -sh * .85 + i * sh * .2, unlike(leather))]
    elif r < .6:
        for i in range(pick(2, 3, 4)):
            items.append(part("strip", sw * .7, .05, .05, -sh * .75 + i * sh * .17, unlike(leather), deg(U(-30, 30)), c, .5))
    return items


def snail(c):
    foot = col()
    shell = col()
    items = []
    fl = U(1.2, 1.6)
    items.append(part(pick("leaf", "moonup", "strip", "drop", "oval"), fl, U(.17, .3), 0, .34, foot, 0, c * .6, .6, True))
    hx = fl * U(.36, .45)
    nh = U(.3, .55)
    items.append(part(pick("strip", "taper", "oval", "leaf"), nh, U(.16, .27), hx, .34 - nh * .45, foot, -PI / 2 + deg(U(-5, 30)), c, .6))
    d = U(.75, 1.0)
    sx, sy = U(-.3, -.08), .3 - d * .48
    items.append(part(pick("disc", "disc", "blob", "oval"), d, d * U(.85, 1.05), sx, sy, shell, 0, c * .5, .5))
    r = RNG.random()
    if r < .8:
        s2 = unlike(shell, least=80)
        items.append(part(pick("disc", "blob"), d * .66, d * .62, sx + .03, sy + .03, s2, 0, c * .6, .4))
        if P(.7):
            items.append(part(pick("disc", "blob"), d * .36, d * .34, sx + .05, sy + .05, shell, 0, c * .6, .4))
    elif r < .92:
        for i in range(pick(3, 4)):
            items.append(part("strip", d * .8, .05, sx, sy, unlike(shell), PI * i / 4 + U(-.2, .2), c, .4))
    for i in range(2 if P(.85) else 1):
        a = -PI / 2 + deg(U(-28, 8) if i == 0 else U(14, 45))
        ln = U(.24, .42)
        bx, by = hx + .05, .34 - nh * .85
        items.append(part("strip", ln, U(.04, .07), bx + np.cos(a) * ln / 2, by + np.sin(a) * ln / 2, foot, a, c * .4, .4))
        d2 = U(.08, .15)
        items.append(item(shape("disc", d2, d2), bx + np.cos(a) * ln, by + np.sin(a) * ln, eyecol(foot) if P(.6) else foot))
    return items


def flower(c):
    petal = col()
    centre = unlike(petal, col)
    n = pick(4, 5, 5, 6, 6, 7, 8)
    items = []
    if P(.65):
        green = rgb(U(.22, .42), U(.5, .9), U(.35, .8)) if P(.8) else col()
        items.append(part("strip", U(1.0, 1.6), U(.07, .14), 0, U(.8, 1.0), green, PI / 2 + deg(U(-8, 8)), c * .5, .6))
        for i in range(pick(0, 1, 2)):
            s = 1 if i == 0 else -1
            items.append(part("leaf", U(.35, .6), U(.17, .28), s * .25, U(.8, 1.2), green, -s * deg(U(10, 45)), c, .6, s < 0))
    start = U(0, 6)
    pl, pw = U(.4, .68), U(.22, .46)
    k = pick("leaf", "oval", "drop", "blob", "disc", "moonup", "tri")
    for i in range(n):
        a = start + i * 2 * PI / n + RNG.normal(0, .08 * c)
        r = U(.34, .46)
        items.append(part(k, pl, pw, np.cos(a) * r, np.sin(a) * r, petal, a, c * .6, .6, k in ("drop", "tri")))
    d = U(.3, .55)
    items.append(part(pick("disc", "disc", "blob"), d, d, 0, 0, centre, 0, c, .5))
    return items


def boat(c):
    hull = col()
    sail = unlike(hull, col, 60)
    items = []
    hh = U(.22, .42)
    mh = U(.55, 1.0)
    mx = U(-.12, .14)
    items.append(part("strip", mh + .1, U(.035, .07), mx, -mh / 2, col(), PI / 2, c * .3, .4))
    sw, sh = U(.34, .65), mh * U(.6, .92)
    s = pick(-1, 1)

    def sail_tri(side, w, h):
        v = np.array([[0, -h / 2], [side * w, h / 2], [0, h / 2]], float) - [side * w / 3, h / 6]
        return item(tear(v, U(.004, .025)), mx + side * (w / 3 + .03) + RNG.normal(0, .03 * c),
                    -mh + h * .67 + RNG.normal(0, .03 * c), sail, RNG.normal(0, .1 * c))

    k = RNG.random()
    if k < .65:
        items.append(sail_tri(s, sw, sh))
        if P(.55):
            items.append(sail_tri(-s, sw * U(.55, .9), sh * U(.6, .95)))
    else:
        items.append(part(pick("quad", "moonup", "strip"), sw * 1.2, sh * .7, mx, -mh * .6, sail, 0, c, .6))
    if P(.3):
        items.append(part("tri", U(.16, .3), U(.1, .18), mx + .1, -mh - .06, col(), 0, c, .5))
    if P(.5):
        items.append(part(pick("moondown", "moondown", "quad"), 1.0, hh, 0, hh / 2, hull, 0, c * .6, .6))
    else:
        v = np.array([[-.55, 0], [.55, 0], [U(.25, .42), hh], [-U(.25, .42), hh]])
        items.append(item(tear(v, U(.004, .02)), RNG.normal(0, .02 * c), 0, hull, RNG.normal(0, .06 * c)))
    if P(.45):
        blue = rgb(U(.5, .66), U(.35, .9), U(.45, 1))
        for i in range(pick(1, 2, 3)):
            items.append(part(pick("strip", "leaf", "moonup"), U(.7, 1.5), U(.07, .15), U(-.2, .2), hh + .03 + i * .1, blue, 0, c * .4, .4))
    if P(.15):
        for i in range(pick(2, 3)):
            items.append(item(shape("disc", .11, .11), -.25 + i * .22, hh * .4, unlike(hull)))
    return items


def face(c):
    skin = rgb(U(.04, .11), U(.2, .65), U(.45, 1)) if P(.5) else col()
    h = U(.9, 1.25)
    items = []
    hair = col()
    if P(.25):
        items.append(part(pick("moonup", "blob"), 1.15, h * .8, 0, -h * .22, hair, 0, c, .5))
    if P(.3):
        for sx in (-1, 1):
            items.append(part("oval", .2, .3, sx * .52, 0, skin, 0, c, .5))
    items.append(part(pick("oval", "disc", "blob", "quad"), 1.0, h, 0, 0, skin, 0, c * .5, .5))
    if P(.4):
        for i in range(pick(1, 3, 4, 5)):
            items.append(part(pick("tri", "leaf", "strip", "moonup"), U(.2, .5), U(.1, .22), U(-.35, .35), -h * U(.42, .52), hair,
                              -PI / 2 + U(-.6, .6), c, .5))
    ey = -h * U(.08, .2)
    ex = U(.16, .26)
    for sx in (-1, 1):
        if P(.25):
            items.append(item(shape("disc", .2, .18), sx * ex, ey, rgb(0, 0, .97)))
        items += eye(sx * ex, ey, U(.08, .16), skin, c)
        if P(.25):
            items.append(part("strip", .24, .05, sx * ex, ey - .16, hair, sx * U(-.2, .2), c, .4))
    mc = unlike(skin, lambda: rgb(U(-.04, .03), U(.6, .95), U(.4, .9)) if P(.6) else col())
    if P(.7):
        items.append(part(pick("tri", "strip", "oval", "leaf"), U(.14, .25), U(.07, .14), 0, h * U(.02, .1), skin * U(.7, .88) if P(.6) else col(),
                          PI / 2 + U(-.15, .15), c, .4))
    items.append(part(pick("moondown", "moondown", "strip", "leaf", "moonup"), U(.3, .55), U(.06, .17), 0, h * U(.23, .33), mc, U(-.1, .1), c, .5))
    return items


# ---------------------------------------------------------------- mess

def random_piece():
    """one scrap such as a deal might hold, in duck-body units (1 = 250 mat units)"""
    r = RNG.random()
    if r < .2:
        w = U(.75, 1.2)
        return shape(pick("oval", "blob", "moonup", "quad", "tri", "leaf", "drop"), w, w * U(.45, .8)), col()
    if r < .42:
        w = U(.4, .62)
        return shape(pick("oval", "blob", "disc", "quad", "moonup"), w, w * U(.75, 1.05)), col()
    if r < .65:
        w = U(.2, .42)
        return shape(pick("tri", "leaf", "strip", "drop", "taper"), w, w * U(.3, .7)), orange() if P(.45) else col()
    if r < .8:
        d = U(.07, .14)
        return shape("disc", d, d), eyecol(anycol())
    w = U(.2, .9)
    return shape(pick("strip", "tri", "leaf", "quad", "moonup", "oval", "blob"), w, w * U(.12, .8)), col()


def scatter(pieces, spread):
    return [item(p, U(-spread, spread), U(-spread, spread) * U(.6, 1), c, U(0, 2 * PI), P(.5)) for p, c in pieces]


def mess(c):
    mode = pick("heap", "heap", "heap", "heap", "rows", "single", "stack", "big", "half", "half", "half", "apart", "wrong",
                "wrong", "wrong", "wrong", "pile", "parts")
    if mode == "heap":
        return scatter([random_piece() for _ in range(int(RNG.integers(2, 12)))], U(.15, .95))
    if mode == "rows":
        ps = [random_piece() for _ in range(int(RNG.integers(5, 12)))]
        out, x, y, rowh = [], 0.0, 0.0, 0.0
        width = U(1.6, 2.6)
        for p, cc in ps:
            w, h = np.ptp(p, axis=0)
            if x + w > width and x > 0:
                x, y, rowh = 0.0, y + rowh + .08, 0.0
            out.append(item(p, x + w / 2, y + U(0, .08), cc, RNG.normal(0, .15) if P(.8) else U(0, 6)))
            x += w + U(.04, .15)
            rowh = max(rowh, h)
        return out
    if mode == "single":
        p, cc = random_piece()
        return [item(p, 0, 0, cc, U(0, 6), P(.5))]
    if mode == "stack":
        ps = [random_piece() for _ in range(int(RNG.integers(5, 11)))]
        ps.sort(key=lambda t: -np.ptp(t[0], axis=0).prod() + U(-.1, .1))
        return scatter(ps, U(0, .1))
    if mode == "strips":  # lumps with sticks laid across: not every stripe is water
        out = scatter([random_piece() for _ in range(int(RNG.integers(1, 5)))], U(.1, .4))
        for _ in range(pick(1, 1, 2, 3)):
            w = U(.6, 1.3)
            out.insert(int(RNG.integers(len(out) + 1)),
                       item(shape("strip", w, U(.05, .16)), U(-.3, .3), U(-.3, .3), col(), U(0, PI)))
        return out
    if mode == "pile":
        return scatter([random_piece() for _ in range(int(RNG.integers(5, 11)))], U(.2, .45))
    if mode == "big":
        w = U(.8, 1.3)
        out = [item(shape(pick("oval", "blob", "moonup", "quad", "tri", "leaf", "moondown", "drop"), w, w * U(.4, .9)), 0, 0, col(), deg(U(-25, 25)))]
        for _ in range(pick(0, 0, 1, 2)):
            d = U(.08, .15)
            out.append(item(shape("disc", d, d), U(-.3, .3), U(-.15, .15), eyecol(out[0][1])))
        return out
    body_c, head_c, beak_c, wing_c = duck_palette()
    H = U(.42, .72)
    body = part(pick("oval", "blob", "moonup", "moondown", "quad", "leaf", "drop"), 1.0, H, 0, 0, body_c, deg(U(-12, 8)), c, .5)
    D = U(.34, .56)
    hx, hy = U(.24, .46), -H / 2 - U(0, .35) * D
    L = D * U(.4, .75)

    def head_at(x, y):
        return part(pick("oval", "disc", "blob", "quad"), D, D * U(.85, 1.05), x, y, head_c, 0, c, .5)

    def beak_at(x, y, ang):
        return part(pick("tri", "tri", "leaf", "strip", "taper", "oval"), L, L * U(.35, .65), x, y, beak_c, ang, c, .5)

    if mode == "half":
        k = pick("body+beak", "body+head", "body+eye", "body+bits", "body+tail", "head", "beak+eye", "body+beakOnTop")
        if k == "body+beak":
            return [body, beak_at(.5 + L * .3, -H * U(-.2, .3), deg(U(-15, 30)))]
        if k == "body+beakOnTop":
            return [body, beak_at(U(.2, .5), -H / 2 - L * .2, deg(U(-60, 10)))] + eye(U(.1, .3), -H * .2, D * .18, body_c, c)
        if k == "body+head":
            return [body, head_at(hx, hy)] + (eye(hx + .08, hy - .06, D * .18, head_c, c) if P(.5) else [])
        if k == "body+eye":
            return [body] + eye(U(.1, .35), -H * .15, U(.07, .14), body_c, c)
        if k == "body+tail":
            return [part("tri", .3, .2, -.55, -H * .2, body_c, deg(U(10, 40)), c, .5, True), body]
        if k == "head":
            return [head_at(0, 0)] + (eye(.1, -.08, D * .2, head_c, c) if P(.6) else [])
        if k == "beak+eye":
            return [beak_at(.2, 0, 0)] + eye(-.05, -.1, D * .2, anycol(), c)
        out = [body]
        for _ in range(pick(1, 2, 3)):
            p, cc = random_piece()
            out.append(item(p * .7, U(-.4, .4), U(-.2, .2), cc, U(0, 6)))
        return out
    if mode == "apart":
        a = U(0, 2 * PI)
        r = U(.95, 1.35)
        ax, ay = np.cos(a) * r, np.sin(a) * r * .75
        return [body, head_at(ax, ay), beak_at(ax + D * .55 + L * .3, ay + .05, 0)] + eye(ax + .08, ay - .07, D * .18, head_c, c)
    if mode == "parts":
        ps = [(body, 0), (head_at(0, 0), 0), (beak_at(0, 0, 0), 0)] + [(e, 0) for e in eye(0, 0, D * .2, head_c)]
        out = []
        for (p, cc), _ in ps:
            out.append(item(p - p.mean(0), U(-.75, .75), U(-.6, .6), cc, U(0, 2 * PI)))
        return out
    # wrong: all the parts, badly placed
    k = pick("beakRear", "headUnder", "headMiddle", "beakOff", "beakIn", "headEnd", "upright", "upside", "shuffled", "beakUp", "beakBody")
    eyes = eye(hx + D * .12, hy - D * .12, D * U(.14, .24), head_c, c)
    beak = beak_at(hx + D * .45 + L * .42, hy + D * .1, deg(U(-10, 20)))
    head = head_at(hx, hy)
    if k == "beakRear":
        beak = part("tri", L, L * .5, -.5 - L * .35, U(-.2, .15), beak_c, PI, c, .5)
    elif k == "beakOff":
        beak = beak_at(U(-.6, .9), U(.35, .65) * pick(1, -1.8), U(0, 6))
    elif k == "beakIn":
        beak = beak_at(hx - D * U(0, .2), hy + D * U(.0, .2), PI + U(-.5, .5))
    elif k == "beakUp":
        beak = beak_at(hx + U(-.1, .1) * D, hy - D * .5 - L * .35, -PI / 2 + U(-.3, .3))
    elif k == "beakBody":
        beak = beak_at(U(-.2, .2), U(-.1, .2), U(-.5, .5))
    elif k == "headUnder":
        hy2 = H / 2 + D * U(.2, .55)
        head, beak = head_at(U(-.3, .3), hy2), beak_at(U(-.3, .3) + D * .7, hy2, U(-.3, .3))
        eyes = eye(.1, hy2 - .06, D * .18, head_c, c)
    elif k == "headMiddle":
        head = head_at(U(-.18, .1), U(-.08, .1))
        beak = beak_at(U(-.1, .25), U(-.05, .12), U(-.5, .5))
        eyes = eye(0, -.05, D * .18, head_c, c)
    elif k == "shuffled":
        return [head_at(0, 0), part("oval", .34, .2, U(-.6, .6), U(-.5, .5), beak_c, U(0, 6)),
                item(body[0] - body[0].mean(0), U(-.4, .4), U(-.4, .4), body_c, U(0, 6))] + eye(U(-.6, .6), U(-.4, .4), D * .2, head_c)
    out = [body, head, beak] + eyes
    if k in ("upright", "upside"):
        a = deg(U(70, 110) * pick(1, -1)) if k == "upright" else deg(U(150, 210))
        cs, sn = np.cos(a), np.sin(a)
        out = [[p @ np.array([[cs, sn], [-sn, cs]]), cc] for p, cc in out]
    if k == "headEnd":  # head stuck on the body's underside corner
        out = [body, head_at(U(.35, .6), H * U(.4, .65)), beak_at(U(.55, .8), H * U(.6, .9), U(.6, 1.6))] + eye(.5, H * .45, D * .18, head_c, c)
    return out


MAKERS = [duck, teapot, fish, cat, rabbit, boot, snail, flower, boat, face, mess]


# ---------------------------------------------------------------- to pictures

def finish(items):
    """whole-picture mirror, tilt, stretch and a size on the mat"""
    a = deg(RNG.normal(0, 7))
    a = float(np.clip(a, -deg(20), deg(20))) if P(.8) else deg(U(-22, 22))
    c, s = np.cos(a), np.sin(a)
    m = np.array([[c, s], [-s, c]])
    mirror = -1 if P(.5) else 1
    scale = np.exp(U(np.log(130), np.log(330)))
    stretch = np.array([np.exp(RNG.normal(0, .07)), np.exp(RNG.normal(0, .07))])
    return [[(p * [mirror * scale, scale] * stretch) @ m, col] for p, col in items]


def render(items):
    counts = np.array([len(p) for p, _ in items], np.int32)
    pts = np.ascontiguousarray(np.concatenate([p for p, _ in items]), np.float64)
    cols = np.ascontiguousarray(np.clip(np.array([c for _, c in items]), 0, 255).astype(np.uint8))
    out = np.empty((3, 48, 48), np.uint8)
    LIB.raster(len(items), counts.ctypes.data_as(ctypes.c_void_p), pts.ctypes.data_as(ctypes.c_void_p),
               cols.ctypes.data_as(ctypes.c_void_p), out.ctypes.data_as(ctypes.c_void_p))
    return out


def sample(label):
    c = U(0, 1) ** 1.3
    if label == 0:
        items = duck(c)
    else:
        items = MAKERS[label](c)
    return finish(items)


def dataset(n, seed):
    global RNG
    RNG = np.random.default_rng(seed)
    weights = np.array([.40] + [.032] * 9 + [0])
    weights[10] = 1 - weights.sum()
    y = RNG.choice(11, n, p=weights)
    X = np.empty((n, 3, 48, 48), np.uint8)
    for i in range(n):
        X[i] = render(sample(int(y[i])))
    return X, y.astype(np.int64)


if __name__ == "__main__":
    import cv2
    import time
    t = time.time()
    rows = []
    for k in range(11):
        row = []
        for i in range(14):
            RNG = np.random.default_rng(1000 * k + i)
            row.append(render(sample(k)).transpose(1, 2, 0)[:, :, ::-1])
        rows.append(np.concatenate([np.pad(r, ((2, 2), (2, 2), (0, 0))) for r in row], 1))
    cv2.imwrite(os.path.join(HERE, "..", "scratch", "gen.png"), cv2.resize(np.concatenate(rows, 0), None, fx=2, fy=2, interpolation=cv2.INTER_NEAREST))
    X, y = dataset(3000, 5)
    print("sec/1000", (time.time() - t) / 3.1)
