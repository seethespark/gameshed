"use strict";
/* Finished things that are not ducks, composed by hand. */
const { P } = require('./stencils.js');

const Y = '#f2c230', O = '#e8731c', W = '#f1ece0', BR = '#8a5a33', TAN = '#b88a55', GR = '#2f7a46', DK = '#1d1a18',
  BL = '#3d6fc4', PK = '#e27a9b', RD = '#c23a2e', GY = '#9a9da1', LB = '#8fc3df', PU = '#7b4f9d', TE = '#2f8c8a';
const eye = (x, y, d, c) => P('spot', d || 24, d || 24, c || DK, x, y);

const pot = c => [P('ribbon', 130, 42, c, 450, 300, -42), P('ribbon', 100, 24, c, 135, 300, -20), P('ribbon', 95, 24, c, 105, 345, 90), P('ribbon', 100, 24, c, 140, 390, 15),
  P('egg', 260, 190, c, 290, 355), P('hump', 130, 50, BR, 290, 245), P('spot', 40, 40, DK, 290, 205)];
const cat = c => [P('wedge', 100, 90, c, 222, 165, -110), P('wedge', 100, 90, c, 378, 165, -70), P('spot', 240, 225, c, 300, 290),
  eye(255, 265, 36), eye(345, 265, 36), P('wedge', 34, 34, PK, 300, 320, 90),
  P('ribbon', 110, 8, DK, 200, 325, 8), P('ribbon', 110, 8, DK, 200, 350, -10), P('ribbon', 110, 8, DK, 400, 325, -8), P('ribbon', 110, 8, DK, 400, 350, 10)];
const fish = c => [P('wedge', 110, 140, c, 130, 300, 0), P('egg', 280, 150, c, 300, 300), eye(385, 275, 30), P('petal', 90, 45, c, 280, 222, -20)];
const rabbit = c => [P('petal', 190, 60, c, 255, 150, -100), P('petal', 190, 60, c, 350, 150, -80), P('spot', 200, 195, c, 300, 320),
  eye(265, 295, 28), eye(335, 295, 28), P('wedge', 26, 26, PK, 300, 345, 90)];
const boot = c => [P('patch', 250, 110, c, 250, 265, 90), P('hump', 230, 105, c, 305, 415), P('ribbon', 245, 26, DK, 305, 475), P('ribbon', 135, 34, TAN, 250, 140)];
const snail = (c, s) => [P('petal', 380, 55, c, 310, 420), P('ribbon', 120, 48, c, 455, 365, -75), P('spot', 210, 205, s, 255, 305), P('spot', 130, 125, Y, 262, 312), P('spot', 60, 58, s, 268, 318),
  P('ribbon', 80, 12, c, 455, 275, -100), P('ribbon', 80, 12, c, 495, 280, -60), eye(448, 232, 22), eye(516, 243, 22)];
const flower = (p, m) => [P('ribbon', 200, 20, GR, 300, 450, 90), P('petal', 90, 45, GR, 345, 470, -30),
  ...[0, 60, 120, 180, 240, 300].map(a => P('petal', 120, 70, p, 300 + 85 * Math.cos(a * Math.PI / 180), 240 + 85 * Math.sin(a * Math.PI / 180), a)), P('spot', 100, 100, m, 300, 240)];
const boat = (h, s) => [P('ribbon', 250, 14, BR, 300, 255, 90), P('wedge', 140, 170, s, 370, 245, 0), P('bowl', 320, 100, h, 300, 425), P('ribbon', 420, 30, LB, 300, 485)];
const face = (s, m) => [P('egg', 250, 290, s, 300, 300, 90), P('hump', 250, 90, BR, 300, 165), eye(258, 275, 30), eye(342, 275, 30),
  P('wedge', 50, 30, '#a87450', 300, 320, 90), P('bowl', 110, 32, m, 300, 380)];

module.exports = {
  teapot: [pot(TE), pot(Y), pot(W)],
  cat: [cat(GY), cat(O), cat(Y).concat([P('potato', 250, 200, Y, 300, 470)])],
  fish: [fish(O), fish(Y), fish(BL)],
  rabbit: [rabbit(TAN), rabbit(W), rabbit(Y)],
  boot: [boot(BR), boot(Y), boot(RD)],
  snail: [snail(GR, BR), snail(Y, RD), snail(TAN, PU)],
  flower: [flower(PK, Y), flower(Y, O), flower(W, Y)],
  boat: [boat(RD, W), boat(BR, Y), boat(Y, O)],
  face: [face('#e0ac7e', RD), face(Y, RD), face(PK, DK)],
};
