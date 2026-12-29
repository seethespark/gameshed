"""Driven by test/parity.js."""
import json
import math
import sys
import numpy as np
import gen

data = json.load(open(sys.argv[1]))
pictures, worst = [], 0.0
for d in data:
    items = []
    for it in d["layout"]:
        s = it["scrap"]
        p = np.array(s["points"], float)
        if it["flipped"]:
            p = p * [-1, 1]
        c, sn = math.cos(it["angle"]), math.sin(it["angle"])
        world = np.stack([it["x"] + c * p[:, 0] - sn * p[:, 1], it["y"] + sn * p[:, 0] + c * p[:, 1]], 1)
        col = np.array([int(s["colour"][i:i + 2], 16) for i in (1, 3, 5)])
        if s["pattern"] != "plain":
            col = (col + [int(s["colour2"][i:i + 2], 16) for i in (1, 3, 5)]) // 2
        items.append([world, col])
    mine = gen.render(items)
    js = np.array(d["picture"]).reshape(3, 48, 48) * 255
    worst = max(worst, float(np.abs(js - mine).max()))
    pictures.append(js)
print(f"rasteriser: {len(data)} layouts, worst pixel difference {worst:.3f} / 255")
if len(sys.argv) > 2:
    import torch
    from model import Net
    net = Net(bn=False)
    net.load_state_dict(torch.load(sys.argv[2]))
    net.eval()
    with torch.no_grad():
        p = net(torch.tensor(np.array(pictures), dtype=torch.float32) / 255 * 2 - 1).softmax(1).numpy()
    diff = np.abs(p - np.array([d["probs"] for d in data])).max()
    print(f"network: largest probability difference, JS against PyTorch, {diff:.2e}")
