/* Same algorithm as Judge.rasterise in judge.js. Build with -ffp-contract=off. */
#include <math.h>
#include <stdlib.h>
#include <string.h>
#define SIZE 48
#define SS 4
#define S (SIZE*SS)
#define PAD 1.12
#define MINSIDE 220.0
static const int MAT[3] = {110, 118, 112};

static int cmp(const void *a, const void *b) {
  double d = *(const double *)a - *(const double *)b;
  return d < 0 ? -1 : d > 0 ? 1 : 0;
}

/* pts: world xy pairs; counts: vertices per polygon; col: rgb per polygon; out: 3*48*48 planar */
void raster(int npoly, const int *counts, const double *pts, const unsigned char *col, unsigned char *out) {
  unsigned char buf[S*S];
  double xs[1024];
  memset(buf, 0, sizeof buf);
  int total = 0;
  for (int p = 0; p < npoly; p++) total += counts[p];
  double minx = 1e9, miny = 1e9, maxx = -1e9, maxy = -1e9;
  for (int i = 0; i < total; i++) {
    double x = pts[2*i], y = pts[2*i+1];
    if (x < minx) minx = x;
    if (x > maxx) maxx = x;
    if (y < miny) miny = y;
    if (y > maxy) maxy = y;
  }
  double w = maxx - minx, h = maxy - miny;
  double side = (w > h ? w : h) * PAD;
  if (!(side > MINSIDE)) side = MINSIDE;
  double x0 = (minx + maxx) / 2 - side / 2, y0 = (miny + maxy) / 2 - side / 2;
  double step = side / S;
  const double *q = pts;
  for (int p = 0; p < npoly; p++) {
    int n = counts[p];
    double lo = 1e9, hi = -1e9;
    for (int i = 0; i < n; i++) { if (q[2*i+1] < lo) lo = q[2*i+1]; if (q[2*i+1] > hi) hi = q[2*i+1]; }
    int j0 = (int)floor((lo - y0) / step - 0.5), j1 = (int)ceil((hi - y0) / step - 0.5);
    if (j0 < 0) j0 = 0;
    if (j1 > S-1) j1 = S-1;
    for (int j = j0; j <= j1; j++) {
      double y = y0 + (j + 0.5) * step;
      int m = 0;
      for (int i = 0, k = n - 1; i < n; k = i++) {
        double ay = q[2*k+1], by = q[2*i+1];
        if ((ay <= y && by > y) || (by <= y && ay > y)) {
          double ax = q[2*k], bx = q[2*i];
          if (m < 1024) xs[m++] = ax + (y - ay) / (by - ay) * (bx - ax);
        }
      }
      qsort(xs, m, sizeof(double), cmp);
      for (int k = 0; k + 1 < m; k += 2) {
        int a = (int)ceil((xs[k] - x0) / step - 0.5), b = (int)ceil((xs[k+1] - x0) / step - 0.5);
        if (a < 0) a = 0;
        if (b > S) b = S;
        if (b > a) memset(buf + j*S + a, p + 1, b - a);
      }
    }
    q += 2*n;
  }
  for (int y = 0; y < SIZE; y++)
    for (int x = 0; x < SIZE; x++) {
      int r = 0, g = 0, b = 0;
      for (int sy = 0; sy < SS; sy++)
        for (int sx = 0; sx < SS; sx++) {
          int v = buf[(y*SS+sy)*S + x*SS+sx];
          if (v) { const unsigned char *c = col + 3*(v-1); r += c[0]; g += c[1]; b += c[2]; }
          else { r += MAT[0]; g += MAT[1]; b += MAT[2]; }
        }
      int o = y*SIZE + x;
      out[o] = (r + 8) / 16;
      out[o + SIZE*SIZE] = (g + 8) / 16;
      out[o + 2*SIZE*SIZE] = (b + 8) / 16;
    }
}
