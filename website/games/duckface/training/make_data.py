"""python3 make_data.py <out_prefix> <n> <seed>"""
import sys
import numpy as np
import gen

X, y = gen.dataset(int(sys.argv[2]), int(sys.argv[3]))
np.save(sys.argv[1] + "_x.npy", X)
np.save(sys.argv[1] + "_y.npy", y)
