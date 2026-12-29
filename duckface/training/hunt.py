"""python3 hunt.py model.pt out_prefix [climbers] [steps] [seed]
Role-blind hill climbers start from random heaps of dealt scraps and push the duck probability up.
Whatever fools the network goes back into training as mess. Look at <out_prefix>.png first: a
climber can also find a real duck."""
import json
import os
import subprocess
import sys
import cv2
import numpy as np
import torch
import gen
from model import Net

torch.set_num_threads(1)
HERE = os.path.dirname(os.path.abspath(__file__))
model, out = sys.argv[1], sys.argv[2]
N = int(sys.argv[3]) if len(sys.argv) > 3 else 600
STEPS = int(sys.argv[4]) if len(sys.argv) > 4 else 300
rng = np.random.default_rng(int(sys.argv[5]) if len(sys.argv) > 5 else 1)
net = Net()
net.load_state_dict(torch.load(model))
net.eval().to(memory_format=torch.channels_last)

js = ("const S=require(process.argv[1]);const r=S.rng(+process.argv[2]);const o=[];"
      "for(let i=0;i<+process.argv[3];i++)o.push(S.deal(1+i%10,r));console.log(JSON.stringify(o))")
deals = json.loads(subprocess.check_output(["node", "-e", js, os.path.join(HERE, "..", "scraps.js"),
                                            str(int(rng.integers(1e9))), str(N)]))


def mean_col(s):
    col = np.array([int(s["colour"][i:i + 2], 16) for i in (1, 3, 5)])
    if s["pattern"] != "plain":
        col = (col + [int(s["colour2"][i:i + 2], 16) for i in (1, 3, 5)]) // 2
    return col


def world(p, st):
    x, y, a, f = st
    if f:
        p = p * [-1, 1]
    c, s = np.cos(a), np.sin(a)
    return p @ np.array([[c, s], [-s, c]]) + [x, y]


def place():
    return [rng.uniform(150, 450), rng.uniform(150, 450), rng.uniform(0, 6.3) if rng.random() < .6 else rng.normal(0, .3), bool(rng.random() < .5)]


scraps = [[(np.array(s["points"], float), mean_col(s)) for s in d] for d in deals]
states = []
for d in scraps:
    k = int(rng.integers(3, len(d) + 1))
    states.append([(int(i), place()) for i in rng.permutation(len(d))[:k]])


def mutate(n, st):
    st = [(i, list(p)) for i, p in st]
    r = rng.random()
    j = int(rng.integers(len(st)))
    big = 1 if rng.random() < .4 else .25
    if r < .45:
        st[j][1][0] = float(np.clip(st[j][1][0] + rng.normal(0, 60 * big), 0, 600))
        st[j][1][1] = float(np.clip(st[j][1][1] + rng.normal(0, 60 * big), 0, 600))
    elif r < .68:
        st[j][1][2] += rng.normal(0, 1.2 * big)
    elif r < .74:
        st[j][1][3] = not st[j][1][3]
    elif r < .82:
        it = st.pop(j)
        st.insert(int(rng.integers(len(st) + 1)), it)
    elif r < .9 and len(st) > 2:
        st.pop(j)
    else:
        used = {i for i, _ in st}
        free = [i for i in range(len(scraps[n])) if i not in used]
        if free:
            near = st[j][1]
            st.insert(int(rng.integers(len(st) + 1)), (int(rng.choice(free)), [near[0] + rng.normal(0, 80), near[1] + rng.normal(0, 80), rng.normal(0, 1), bool(rng.random() < .5)]))
    return st


def items(n, st):
    return [[world(scraps[n][i][0], p), scraps[n][i][1]] for i, p in st]


def score(layouts):
    X = np.stack([gen.render(l) for l in layouts])
    with torch.no_grad():
        p = net(torch.from_numpy(X).float().div_(127.5).sub_(1).contiguous(memory_format=torch.channels_last)).softmax(1)[:, 0]
    return p.numpy(), X


best, _ = score([items(n, s) for n, s in enumerate(states)])
for step in range(STEPS):
    cand = [mutate(n, s) for n, s in enumerate(states)]
    p, _ = score([items(n, s) for n, s in enumerate(cand)])
    for n in range(N):
        if p[n] > best[n]:
            best[n], states[n] = p[n], cand[n]
print(f"climbers over 0.75: {(best >= .75).mean():.3f}   over 0.5: {(best >= .5).mean():.3f}   mean scraps {np.mean([len(s) for s in states]):.1f}")
found = [n for n in np.argsort(-best) if best[n] >= .4 and len(states[n]) >= 6]  # a few pieces in order may be a real duck
pics = []
for n in found:
    base = items(n, states[n])
    for _ in range(8):
        gen.RNG = rng
        everything = np.concatenate([p for p, _ in base])
        mid = (everything.min(0) + everything.max(0)) / 2
        pics.append(gen.render(gen.finish([[(p - mid) / 250 + rng.normal(0, .008, 2), c] for p, c in base])))
np.save(out + "_x.npy", np.array(pics, np.uint8).reshape(-1, 3, 48, 48))
np.save(out + "_y.npy", np.full(len(pics), 10, np.int64))
if found:
    shown = [cv2.resize(gen.render(items(n, states[n])).transpose(1, 2, 0)[:, :, ::-1], (144, 144), interpolation=cv2.INTER_NEAREST) for n in found[:80]]
    while len(shown) % 10:
        shown.append(np.zeros_like(shown[0]))
    cv2.imwrite(out + ".png", np.concatenate([np.concatenate([np.pad(s, ((2, 2), (2, 2), (0, 0))) for s in shown[i:i + 10]], 1) for i in range(0, len(shown), 10)]))
