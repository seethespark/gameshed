"""python3 export.py model.pt : fold batch norm, quantise to int8, write into judge.js.
Also saves <model>.q.pt, the quantised network, for the parity check."""
import base64
import json
import os
import re
import sys
import numpy as np
import torch
from model import LAYERS, Net

HERE = os.path.dirname(os.path.abspath(__file__))
net = Net()
net.load_state_dict(torch.load(sys.argv[1]))
net.eval()
q = Net(bn=False)
blob = bytearray()


def pack(w):
    scale = w.flatten(1).abs().amax(1).clamp_min(1e-9) / 127
    scale = torch.tensor([float(f"{v:.6g}") for v in scale.tolist()])
    shape = [-1] + [1] * (w.dim() - 1)
    i = torch.round(w / scale.view(shape)).clamp(-127, 127)
    blob.extend(i.numpy().astype(np.int8).tobytes())
    return [float(f"{v:.6g}") for v in scale.tolist()], i * scale.view(shape)


def short(b):
    vals = [float(f"{v:.5g}") for v in b.tolist()]
    return vals, torch.tensor(vals)


meta = {"layers": [], "head": {}}
with torch.no_grad():
    for n, (k, s, c) in enumerate(LAYERS):
        conv, bn = net.convs[n], net.bns[n]
        g = bn.weight / torch.sqrt(bn.running_var + bn.eps)
        w = conv.weight * g.view(-1, 1, 1, 1)
        b = bn.bias - bn.running_mean * g
        scale, wq = pack(w)
        bias, bq = short(b)
        q.convs[n].weight.copy_(wq)
        q.convs[n].bias.copy_(bq)
        meta["layers"].append({"k": k, "s": s, "scale": scale, "bias": bias})
    scale, wq = pack(net.head.weight)
    bias, bq = short(net.head.bias)
    q.head.weight.copy_(wq)
    q.head.bias.copy_(bq)
    meta["head"] = {"scale": scale, "bias": bias}
meta["data"] = base64.b64encode(bytes(blob)).decode()
path = os.path.join(HERE, "..", "judge.js")
src = open(path).read()
text = "/*WEIGHTS*/\n  const NET = " + json.dumps(meta, separators=(",", ":")) + ";\n  /*END*/"
src = re.sub(r"/\*WEIGHTS\*/.*?/\*END\*/", lambda m: text, src, flags=re.S)
open(path, "w").write(src)
torch.save(q.state_dict(), sys.argv[1] + ".q.pt")
print("params", sum(p.numel() for p in q.parameters()), "judge.js bytes", len(src))
