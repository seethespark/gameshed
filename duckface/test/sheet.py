"""python3 sheet.py layouts.json out.png  : draw layouts as a player would see them (ragged scraps with a soft shadow)."""
import json
import math
import sys
import cv2
import numpy as np


def draw(layout, size=240):
    k = size / 600 * 2
    img = np.full((size * 2, size * 2, 3), (88, 104, 72), np.uint8)
    for it in layout:
        s = it["scrap"]
        c, sn, f = math.cos(it["angle"]), math.sin(it["angle"]), -1 if it["flipped"] else 1
        pts = np.array([[it["x"] + c * f * x - sn * y, it["y"] + sn * f * x + c * y] for x, y in s["points"]]) * k
        col = [int(s["colour"][i:i + 2], 16) for i in (5, 3, 1)]
        if s["pattern"] != "plain":
            col = [(a + int(s["colour2"][i:i + 2], 16)) // 2 for a, i in zip(col, (5, 3, 1))]
        cv2.fillPoly(img, [(pts + 5).astype(np.int32)], (50, 58, 42), cv2.LINE_AA)
        cv2.fillPoly(img, [pts.astype(np.int32)], col, cv2.LINE_AA)
    return cv2.resize(img, (size, size), interpolation=cv2.INTER_AREA)


def sheet(entries, path, cols=6, size=220):
    cells = []
    for e in entries:
        cell = draw(e["layout"], size)
        bar = np.full((22, size, 3), 245, np.uint8)
        cv2.putText(bar, e.get("label", "")[:36], (3, 15), cv2.FONT_HERSHEY_SIMPLEX, .38, (20, 20, 20), 1, cv2.LINE_AA)
        cells.append(np.pad(np.concatenate([cell, bar]), ((2, 2), (2, 2), (0, 0))))
    while len(cells) % cols:
        cells.append(np.zeros_like(cells[0]))
    cv2.imwrite(path, np.concatenate([np.concatenate(cells[i:i + cols], 1) for i in range(0, len(cells), cols)]))


if __name__ == "__main__":
    sheet(json.load(open(sys.argv[1])), sys.argv[2])
