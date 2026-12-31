"""python3 train.py <epochs> <out.pt> <prefix> [prefix...]   (uint8 pictures from make_data.py / hunt.py)"""
import os
import sys
import time
import numpy as np
import torch
import torch.nn.functional as F
from model import Net

torch.set_num_threads(1)
torch.manual_seed(1)
epochs, out, prefixes = int(sys.argv[1]), sys.argv[2], sys.argv[3:]
# a prefix may be given as name:count to use only part of it
parts = [(p.split(":")[0], int(p.split(":")[1]) if ":" in p else None) for p in prefixes]
sizes = [len(np.load(p + "_y.npy")[:k]) for p, k in parts]
X = np.empty((sum(sizes), 3, 48, 48), np.uint8)
at = 0
for (p, k), m in zip(parts, sizes):
    X[at:at + m] = np.load(p + "_x.npy", mmap_mode="r")[:k]
    at += m
y = np.concatenate([np.load(p + "_y.npy")[:k] for p, k in parts])
X, y = torch.from_numpy(X), torch.from_numpy(y)
n = len(y)
perm = torch.randperm(n)
val, tr = perm[:8000], perm[8000:]
MAT = torch.tensor([110, 118, 112], dtype=torch.float32).view(1, 3, 1, 1) / 255 * 2 - 1
net = Net()
if os.environ.get("INIT"):  # carry on from an earlier network
    net.load_state_dict(torch.load(os.environ["INIT"]))
net.to(memory_format=torch.channels_last)
LR = float(os.environ.get("LR", "0.009"))
B = 256
steps = len(tr) // B
opt = torch.optim.AdamW(net.parameters(), lr=1e-3, weight_decay=0.08)
sched = torch.optim.lr_scheduler.OneCycleLR(opt, LR, total_steps=steps * epochs, pct_start=0.12, final_div_factor=200)


def floats(i):
    return X[i].float().div_(127.5).sub_(1)


def augment(x):
    flip = torch.rand(len(x)) < .5
    x[flip] = x[flip].flip(3)
    # small shifts, filled with mat, in four groups so each batch mixes offsets
    padded = MAT.expand(len(x), 3, 54, 54).clone()
    for g in range(4):
        dx, dy = np.random.randint(0, 7, 2)
        padded[g::4, :, dy:dy + 48, dx:dx + 48] = x[g::4]
    return padded[:, :, 3:51, 3:51]


for ep in range(epochs):
    t = time.time()
    net.train()
    order = tr[torch.randperm(len(tr))]
    total = 0
    for s in range(steps):
        i = order[s * B:(s + 1) * B]
        x = augment(floats(i)).contiguous(memory_format=torch.channels_last)
        loss = F.cross_entropy(net(x), y[i], label_smoothing=0.04)
        opt.zero_grad(set_to_none=True)
        loss.backward()
        opt.step()
        sched.step()
        total += loss.item()
    net.eval()
    with torch.no_grad():
        p = torch.cat([net(floats(val[k:k + 1000])).softmax(1) for k in range(0, len(val), 1000)])
    yv = y[val]
    duck = p[:, 0] >= .75
    print(f"ep {ep} loss {total / steps:.3f} acc {(p.argmax(1) == yv).float().mean():.3f} "
          f"duckpass {duck[yv == 0].float().mean():.3f} mess {duck[yv == 10].float().mean():.4f} "
          f"other {duck[(yv > 0) & (yv < 10)].float().mean():.4f} {time.time() - t:.0f}s", flush=True)
    torch.save(net.state_dict(), out)
