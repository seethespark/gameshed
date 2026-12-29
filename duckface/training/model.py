import numpy as np
import torch
import torch.nn as nn
import torch.nn.functional as F

# kernel, stride, channels
LAYERS = [(5, 2, 16), (3, 2, 32), (3, 1, 32), (3, 2, 48), (3, 2, 64)]


class Net(nn.Module):
    def __init__(self, bn=True):
        super().__init__()
        self.convs, self.bns = nn.ModuleList(), nn.ModuleList()
        cin = 3
        for k, s, c in LAYERS:
            self.convs.append(nn.Conv2d(cin, c, k, s, (k - 1) // 2, bias=not bn))
            self.bns.append(nn.BatchNorm2d(c) if bn else nn.Identity())
            cin = c
        self.head = nn.Linear(2 * cin, 11)

    def forward(self, x):
        for conv, bn in zip(self.convs, self.bns):
            x = F.relu(bn(conv(x)))
        return self.head(torch.cat([x.mean((2, 3)), x.amax((2, 3))], 1))
