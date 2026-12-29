"use strict";
/* Ducks composed by hand, coordinate by coordinate, on the 600 x 600 mat.
   P(shape, width, height, colour, x, y, degrees, flipped) */
const { P } = require('./stencils.js');

const Y = '#f2c230', Y2 = '#f7d95c', O = '#e8731c', O2 = '#f09226', W = '#f1ece0', BR = '#8a5a33', TAN = '#b88a55',
  GR = '#2f7a46', DK = '#1d1a18', BL = '#3d6fc4', NB = '#25386b', PK = '#e27a9b', RD = '#c23a2e', GY = '#9a9da1',
  LB = '#8fc3df', PU = '#7b4f9d', CR = '#e9dcb8', TE = '#2f8c8a', OL = '#7d7f3a';

const eye = (x, y, d, c) => P('spot', d || 24, d || 24, c || DK, x, y);

module.exports = {
  'classic bath duck': [P('potato', 260, 165, Y, 270, 370), P('spot', 135, 130, Y, 370, 248), P('wedge', 80, 46, O, 462, 262), eye(392, 228)],
  'three pieces only': [P('egg', 250, 160, Y, 270, 360), P('egg', 125, 120, Y, 375, 255), P('wedge', 75, 45, O, 460, 260)],
  'white farm duck with legs': [P('ribbon', 80, 18, O, 255, 462, 92), P('ribbon', 80, 18, O, 320, 462, 86), P('wedge', 46, 24, O, 272, 500), P('wedge', 46, 24, O, 336, 500),
    P('egg', 260, 160, W, 280, 370, -8), P('potato', 115, 112, W, 395, 240), P('wedge', 72, 40, O, 478, 250, 6), eye(412, 222), P('wedge', 75, 55, W, 140, 335, 200)],
  'mallard': [P('egg', 270, 150, BR, 270, 370), P('potato', 120, 115, GR, 395, 262), P('petal', 72, 36, Y, 478, 276, 12), eye(415, 245, 20, W), eye(417, 246, 10), P('petal', 150, 70, TAN, 250, 360, 8), P('wedge', 80, 50, DK, 125, 340, 195)],
  'swimming on a blue strip': [P('hump', 270, 135, Y, 280, 365), P('spot', 130, 130, Y, 375, 260), P('wedge', 70, 44, O, 460, 272), eye(396, 240), P('ribbon', 420, 40, BL, 290, 438)],
  'swimming, two waves, no eye': [P('hump', 250, 130, CR, 300, 340), P('egg', 115, 110, CR, 400, 240), P('wedge', 68, 40, O2, 480, 248), P('ribbon', 300, 30, LB, 260, 410, -3), P('ribbon', 260, 28, BL, 340, 445, 4)],
  'sitting duck': [P('hump', 300, 120, TAN, 270, 390), P('potato', 125, 115, TAN, 385, 300), P('petal', 78, 38, O, 468, 315, 8), eye(405, 282)],
  'looking back': [P('egg', 270, 165, Y, 300, 390), P('spot', 130, 128, Y, 340, 262), P('wedge', 76, 44, O, 248, 272, 0, true), eye(318, 244), P('wedge', 70, 55, Y, 445, 345, -30)],
  'head down, feeding': [P('egg', 250, 150, BR, 240, 340, 14), P('potato', 120, 115, BR, 392, 390), P('wedge', 74, 42, Y, 462, 430, 40), eye(412, 374, 22, W)],
  'head held high on a neck': [P('egg', 260, 150, W, 250, 400), P('ribbon', 150, 48, W, 350, 290, -68), P('egg', 115, 100, W, 388, 215), P('wedge', 72, 38, O, 465, 220), eye(405, 200), P('petal', 140, 60, GY, 235, 395, -6)],
  'facing left': [P('potato', 260, 165, Y2, 330, 370), P('spot', 135, 130, Y2, 230, 250), P('wedge', 80, 46, O, 138, 262, 0, true), eye(208, 230)],
  'facing left with wing and tail': [P('wedge', 90, 60, BR, 480, 335, -25), P('egg', 250, 155, TAN, 340, 375), P('potato', 118, 112, TAN, 222, 270), P('petal', 70, 34, O, 143, 285, -8, true), eye(204, 252), P('petal', 135, 60, BR, 355, 372, -12, true)],
  'blue duck, pink beak': [P('egg', 260, 160, BL, 270, 370), P('potato', 130, 125, BL, 372, 252), P('wedge', 78, 44, PK, 462, 264), eye(392, 232, 24, W), eye(394, 233, 12)],
  'red duck, yellow beak': [P('potato', 250, 155, RD, 280, 370), P('egg', 128, 120, RD, 382, 255), P('wedge', 74, 42, Y, 470, 268), eye(402, 236, 22, W)],
  'purple duck, green bill': [P('egg', 240, 150, PU, 280, 360), P('spot', 125, 122, PU, 378, 252), P('petal', 82, 36, '#7fc34a', 468, 265, 6), eye(398, 235)],
  'grey duck': [P('potato', 270, 160, GY, 270, 375), P('egg', 120, 112, '#5b6066', 385, 258), P('wedge', 76, 40, O, 468, 270), eye(404, 240, 20, W)],
  'wonky paper quads': [P('patch', 250, 145, Y, 265, 370, -4), P('patch', 115, 108, Y, 372, 258, 6), P('wedge', 80, 48, O, 462, 268), eye(390, 240)],
  'half moon body, strip beak': [P('bowl', 280, 135, Y, 265, 375), P('spot', 122, 122, Y, 372, 262), P('ribbon', 75, 26, O, 460, 276, 8), eye(392, 244)],
  'leaf body': [P('petal', 300, 160, TE, 260, 380, -8), P('spot', 120, 118, TE, 375, 265), P('wedge', 72, 42, Y, 458, 276), eye(394, 248, 22, W)],
  'teardrop body': [P('drop', 280, 160, W, 265, 372, 0), P('spot', 120, 116, W, 380, 250), P('petal', 74, 36, O2, 464, 262, 10), eye(400, 232)],
  'gaps between pieces': [P('egg', 240, 140, Y, 260, 390), P('spot', 118, 118, Y, 385, 248), P('wedge', 68, 40, O, 488, 255), eye(403, 230)],
  'big head duckling': [P('egg', 200, 140, Y2, 270, 380), P('spot', 160, 155, Y2, 345, 255), P('wedge', 74, 46, O, 448, 275), eye(375, 232, 30)],
  'small head long body': [P('egg', 320, 150, BR, 260, 380), P('spot', 105, 102, BR, 412, 288), P('wedge', 66, 36, Y, 490, 298), eye(428, 272, 20, W)],
  'huge bill': [P('potato', 250, 150, W, 250, 375), P('egg', 125, 118, W, 355, 262), P('petal', 120, 52, O, 458, 280, 8), eye(378, 242)],
  'tipped up 18 degrees': [P('potato', 250, 155, Y, 275, 385, -18), P('spot', 125, 122, Y, 350, 237, -18), P('wedge', 76, 44, O, 436, 222, -18), eye(364, 214)],
  'tipped down 18 degrees': [P('potato', 250, 155, Y, 255, 330, 18), P('spot', 125, 122, Y, 395, 270, 18), P('wedge', 76, 44, O, 480, 308, 18), eye(420, 258)],
  'small in a corner': [P('egg', 130, 82, Y, 130, 160), P('spot', 66, 64, Y, 182, 100), P('wedge', 40, 24, O, 228, 106), eye(192, 90, 18)],
  'very large': [P('egg', 370, 235, Y, 250, 400), P('spot', 190, 185, Y, 400, 220), P('wedge', 110, 66, O, 525, 240), eye(428, 195, 32)],
  'newsprint and gingham': [P('egg', 260, 160, '#d9d4c3', 270, 370), P('potato', 122, 118, '#d9d4c3', 372, 255), P('wedge', 76, 42, '#b9493c', 458, 266), eye(392, 236)],
  'felt wing contrasting': [P('egg', 265, 165, Y, 270, 372), P('spot', 130, 128, Y, 376, 250), P('wedge', 76, 44, O, 466, 262), eye(398, 232), P('petal', 140, 72, TE, 250, 372, 10)],
  'long-legged standing': [P('ribbon', 110, 20, O, 240, 450, 100), P('ribbon', 110, 20, O, 305, 450, 82), P('hump', 250, 140, OL, 265, 340), P('egg', 112, 108, OL, 372, 250), P('wedge', 72, 36, O, 452, 258), eye(390, 232, 20, W)],
  'front face, plain': [P('spot', 270, 260, Y, 300, 290), eye(250, 245, 30), eye(350, 245, 30), P('egg', 190, 75, O, 300, 345)],
  'front face, big flat bill': [P('potato', 250, 250, W, 300, 280), eye(255, 235, 34), eye(345, 235, 34), P('potato', 215, 68, O, 300, 340)],
  'front face with tuft and two mandibles': [P('petal', 70, 28, Y, 300, 140, -80), P('egg', 260, 255, Y, 300, 290), eye(255, 250, 28), eye(345, 250, 28), P('bowl', 140, 50, '#c4591a', 300, 385), P('egg', 190, 60, O, 300, 350)],
  'front face on a body': [P('egg', 320, 180, Y, 300, 450), P('spot', 210, 205, Y, 300, 270), eye(265, 240, 26), eye(335, 240, 26), P('petal', 145, 56, O, 300, 312)],
  'front face, green with yellow bill': [P('potato', 240, 235, GR, 300, 290), eye(258, 250, 34, W), eye(342, 250, 34, W), eye(258, 252, 16), eye(342, 252, 16), P('egg', 175, 70, Y, 300, 345)],
  'messy overlap': [P('potato', 255, 170, Y, 285, 372, 9), P('patch', 135, 125, Y, 362, 278, -14), P('wedge', 92, 50, O, 446, 268, -12), eye(375, 262, 28), P('petal', 120, 55, Y2, 255, 380, 25)],
  'navy duck': [P('egg', 255, 155, NB, 275, 368), P('spot', 126, 122, NB, 378, 255), P('wedge', 76, 44, O, 466, 266), eye(398, 236, 24, W)],
};
