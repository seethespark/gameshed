#!/bin/sh
# Retrain the Quackometer from nothing (about 2 hours on 2 CPU cores). Run from anywhere.
# Look at work/h*.png after each hunt: the climbers find heaps, but sometimes real ducks too.
set -e
T=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$T/../scratch/work" && cd "$T/../scratch/work"
export OMP_NUM_THREADS=1
gcc -O3 -ffp-contract=off -shared -fPIC "$T/raster.c" -o "$T/raster.so" -lm
python3 "$T/make_data.py" d1 200000 11
python3 "$T/make_data.py" d3 70000 13
python3 "$T/make_data.py" d4 70000 14
python3 "$T/make_data.py" d5 70000 15
python3 "$T/train.py" 16 v1.pt d1
python3 "$T/hunt.py" v1.pt h1 1000 300 2
INIT=v1.pt LR=0.003 python3 "$T/train.py" 7 v2.pt d1:120000 d3 d4 h1
python3 "$T/hunt.py" v2.pt h2 900 300 3
INIT=v2.pt LR=0.002 python3 "$T/train.py" 7 v3.pt d5 d3 d4 d1:100000 h1 h2
python3 "$T/hunt.py" v3.pt h3 600 300 9
INIT=v3.pt LR=0.002 python3 "$T/train.py" 6 v4.pt d5 d3 d4 d1:90000 h1 h2 h3
python3 "$T/export.py" v4.pt
node "$T/../test/parity.js" "$PWD/v4.pt.q.pt"
node "$T/../test/run.js"
