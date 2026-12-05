"""우땅이 그림일기 그림 만들기 — 우땅이가 크레파스로 직접 그린 것처럼

assets/diary/*.png (손그림 스티커 조각: 우땅이 동작 · 얼굴 · 날씨 · 소품)을
'아이가 크레파스로 그린 그림'처럼 다시 칠하고, 스티커에 없는 것(하늘 · 풀밭 · 주인 · 욕조 · 공 ·
이불 · 달 · 창문 · 동그라미 표시 · 참 잘했어요 도장)은 크레파스 선으로 직접 그려서 한 장(아틀라스)에 모읍니다.

    python tools/diary_art.py            # pc/diary/art.webp + pc/diary/art.json
    python tools/diary_art.py preview    # + preview_diary_art.png (조각 모아 보기)

  - 테두리: 진한 고동색, 종이 결 때문에 군데군데 끊김
  - 색: 한 방향으로 쓱쓱 문지른 결, 테두리 밖으로 조금 삐져나가거나 덜 칠해짐
  - 흰 부분은 종이 그대로

수첩(PC) · 휴대폰 웹의 그림일기가 이 한 장을 같이 씁니다 (web/diary.js 가 날마다 골라서 배치).
"""
import json
import math
import sys
from pathlib import Path

import cv2
import numpy as np
from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "assets" / "diary"
OUT = ROOT / "pc" / "diary"
PAPER = (255, 253, 244)  # 일기장 종이색 (web/diary.js 의 --paper 와 같게)
ATLAS_W = 1024
QUALITY = 66

# 조각 이름 → 아틀라스에서의 세로 크기(px). 화면에는 이 절반쯤으로 보임
SIZES = {
    "me_thumb": 202, "me_party": 220, "me_walk": 194, "me_eat": 184, "me_cry": 150, "me_shy": 202, "me_kick": 212,
    "me_sleep": 124, "me_hehe": 194, "me_what": 194, "me_laugh": 150, "me_oops": 194, "me_cheer": 194,
    "me_sigh": 184, "me_read": 176, "me_snow": 220, "me_fly": 132,
    "face_laugh": 84, "face_smile": 84, "face_ok": 84, "face_cry": 84, "face_yum": 120,
    "sun": 130, "suncloud": 120, "umbrella": 120, "rainbow": 100, "snowman": 130, "cloud": 90, "wind": 70,
    "banana": 84, "peel": 70, "banana_open": 100, "note1": 80, "note2": 74, "zz": 40, "sparkle": 60, "star": 58,
    "flower": 62, "clover": 64, "drop": 44, "heart": 84, "bush": 54, "ribbon": 66,
}


# ───────────────────────── 크레파스 느낌 ─────────────────────────

def _noise(shape, rng, blur=0.0):
    n = rng.random(shape, dtype=np.float32)
    if blur > 0:
        n = cv2.GaussianBlur(n, (0, 0), blur)
        lo, hi = np.percentile(n, 1), np.percentile(n, 99)
        n = np.clip((n - lo) / max(hi - lo, 1e-6), 0, 1)
    return n


def hatch(shape, rng, angle=-38.0, length=34, gap=0.34, soft=0.22):
    """한 방향으로 문지른 크레파스 결 (0 = 종이가 비침, 1 = 꽉 칠해짐)"""
    h, w = shape
    n = rng.random((h, w), dtype=np.float32)
    k = np.zeros((length, length), np.float32)
    c = length // 2
    cv2.line(k, (0, c), (length - 1, c), 1.0, 1)
    k = cv2.warpAffine(k, cv2.getRotationMatrix2D((c, c), angle, 1.0), (length, length))
    k /= max(k.sum(), 1e-6)
    s = cv2.filter2D(n, -1, k, borderType=cv2.BORDER_REFLECT)
    s = cv2.GaussianBlur(s, (0, 0), 0.7)
    lo, hi = np.percentile(s, 2), np.percentile(s, 98)
    s = np.clip((s - lo) / max(hi - lo, 1e-6), 0, 1)
    press = 0.75 + 0.5 * _noise((h, w), rng, 26)  # 힘 준 곳 · 덜 준 곳
    return np.clip((np.clip(s * press, 0, 1) - gap) / soft, 0, 1)


def tooth(shape, rng, amount=0.35):
    """종이 결: 작은 점들이 안 칠해짐"""
    n = _noise(shape, rng, 0.9)
    return 1.0 - amount * np.clip((0.42 - n) / 0.2, 0, 1)


def wobble(img, rng, amp=2.0, scale=18.0):
    """손 떨림: 그림을 살짝 일그러뜨림"""
    h, w = img.shape[:2]
    dx = (_noise((h, w), rng, scale) - 0.5) * 2 * amp
    dy = (_noise((h, w), rng, scale) - 0.5) * 2 * amp
    gx, gy = np.meshgrid(np.arange(w, dtype=np.float32), np.arange(h, dtype=np.float32))
    return cv2.remap(img, gx + dx.astype(np.float32), gy + dy.astype(np.float32), cv2.INTER_LINEAR,
                     borderMode=cv2.BORDER_CONSTANT, borderValue=0)


def crayonize(rgba, seed=1, line_w=5.0, ink=(58, 40, 30)):
    """RGBA(uint8) 스티커 → 크레파스로 그린 것 같은 RGBA(uint8)"""
    rng = np.random.default_rng(seed)
    pad = 10
    src = cv2.copyMakeBorder(rgba, pad, pad, pad, pad, cv2.BORDER_CONSTANT, value=(0, 0, 0, 0))
    h, w = src.shape[:2]
    rgb = src[..., :3].astype(np.float32)
    a = src[..., 3].astype(np.float32) / 255
    lum = rgb @ np.array([0.299, 0.587, 0.114], np.float32)
    line = np.clip((105 - lum) / 60, 0, 1) * a  # 테두리 (어두운 선)

    # 선 굵기 맞추기 (조각마다 원본 크기가 달라 줄였을 때 선 굵기가 다름)
    dt = cv2.distanceTransform((line > 0.5).astype(np.uint8), cv2.DIST_L2, 3)
    if (dt > 0).any():
        d = (line_w - float(np.percentile(dt[dt > 0], 90)) * 2) / 2
        if abs(d) >= 0.6:
            r = int(round(abs(d)))
            k = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1))
            line = cv2.dilate(line, k) if d > 0 else cv2.erode(line, k)

    # 선을 지운 바탕색
    hole = cv2.dilate((line > 0.25).astype(np.uint8), np.ones((3, 3), np.uint8)) * 255
    base = cv2.inpaint(src[..., :3], hole, 4, cv2.INPAINT_TELEA).astype(np.float32)
    base = cv2.bilateralFilter(base, 7, 40, 5)
    body = cv2.GaussianBlur((a > 0.5).astype(np.float32), (0, 0), 0.8)

    # 흰 부분은 종이로 남김
    mx, mn = base.max(axis=2), base.min(axis=2)
    white = np.clip((mn - 212) / 28, 0, 1) * np.clip((40 - (mx - mn)) / 25, 0, 1)
    paint = body * (1 - white)

    # 칠: 테두리 밖으로 조금 삐져나가고 군데군데 덜 칠해짐
    grow = cv2.dilate(paint, cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (7, 7)))
    grow = wobble(grow, rng, 2.6, 14)
    edge = np.clip(grow - cv2.erode(paint, np.ones((5, 5), np.uint8)), 0, 1)
    grow *= 1 - edge * np.clip((_noise((h, w), rng, 9) - 0.45) / 0.25, 0, 1) * 0.9
    ang = float(rng.uniform(-55, -25))
    ht = np.clip(hatch((h, w), rng, ang, 30) * 0.75 + hatch((h, w), rng, ang + rng.uniform(8, 20), 22, 0.4) * 0.45, 0, 1)
    cover = np.clip(grow, 0, 1) * (0.36 + 0.64 * ht) * tooth((h, w), rng, 0.4)

    # 겹쳐 칠한 곳은 조금 진하게. 밝은 색(노랑)은 탁해지지 않게 덜 어둡게 하고 조금 더 선명하게
    light = np.clip((base.max(axis=2, keepdims=True) - 150) / 90, 0, 1)
    col = base * (0.93 + 0.05 * light - (0.10 - 0.05 * light) * ht[..., None])
    col = np.clip(col + (col - col.mean(axis=2, keepdims=True)) * 0.18, 0, 255)
    out = np.empty((h, w, 3), np.float32)
    out[:] = np.array(PAPER, np.float32)
    out = out * (1 - cover[..., None]) + col * cover[..., None]

    # 테두리: 손 떨림 + 종이 결
    ln = cv2.GaussianBlur(wobble(line, rng, 1.2, 9), (0, 0), 0.6)
    ln = np.clip(ln * 1.25, 0, 1) * (0.78 + 0.22 * _noise((h, w), rng, 1.2)) * tooth((h, w), rng, 0.5)
    out = out * (1 - ln[..., None]) + np.array(ink, np.float32) * ln[..., None]

    # 몸통 안쪽은 종이색으로 덮음 (뒤의 하늘 · 풀밭 칠이 비치지 않게)
    # 알파는 매끈한 테두리 모양만 (결은 색에 들어 있음 → 그림 파일이 훨씬 작아짐)
    sil = np.maximum(np.clip(grow * 1.6, 0, 1), np.clip(cv2.GaussianBlur(line, (0, 0), 1.2) * 2.2, 0, 1))
    alpha = np.clip(np.maximum(body * 0.97, cv2.GaussianBlur(sil, (0, 0), 0.8)), 0, 1)
    res = np.dstack([np.clip(out, 0, 255), alpha * 255]).astype(np.uint8)
    return res[pad - 6:h - pad + 6, pad - 6:w - pad + 6]


def scribble(w, h, color, seed=1, angle=-30.0, dens=0.9, ragged=18, top=True, bottom=True):
    """색칠한 띠 (하늘 · 풀밭): 가장자리가 들쭉날쭉한 크레파스 칠"""
    rng = np.random.default_rng(seed)
    ht = np.clip(hatch((h, w), rng, angle, 46, 0.30, 0.25) * 0.8 + hatch((h, w), rng, angle + 14, 30, 0.42) * 0.4, 0, 1)
    m = np.ones((h, w), np.float32)
    ys = np.arange(h, dtype=np.float32)[:, None]
    for on, dist in ((top, ys), (bottom, (h - 1) - ys)):
        if on:
            e = cv2.GaussianBlur(rng.random((1, w), dtype=np.float32), (0, 0), 7)[0]
            e = (e - e.min()) / max(float(np.ptp(e)), 1e-6) * ragged + 2
            m *= np.clip((dist - e[None, :]) / 5, 0, 1)
    xs = np.arange(w, dtype=np.float32)[None, :]
    m = m * np.clip(xs / 6, 0, 1) * np.clip((w - 1 - xs) / 6, 0, 1)
    c = (np.clip((0.25 + 0.75 * ht) * tooth((h, w), rng, 0.45) * dens, 0, 1))[..., None]
    out = np.empty((h, w, 4), np.float32)
    out[..., :3] = np.array(PAPER, np.float32) * (1 - c) + np.array(color, np.float32) * (0.97 - 0.10 * ht[..., None]) * c
    out[..., 3] = np.clip(m, 0, 1) * 255  # 결은 색에, 알파는 들쭉날쭉한 가장자리만
    return out.astype(np.uint8)


class Pen:
    """크레파스 선으로 직접 그리기 (주인 · 욕조 · 공 · 동그라미 표시)"""

    def __init__(self, w, h, seed=1, ss=3):
        self.w, self.h, self.ss = w, h, ss
        self.rng = np.random.default_rng(seed)
        self.layers = []  # (마스크, 색, 채우기)

    def _pts(self, pts, jit):
        p = np.array(pts, np.float32)
        out = []
        for i in range(len(p) - 1):
            n = max(2, int(np.hypot(*(p[i + 1] - p[i])) / 6))
            for t in np.linspace(0, 1, n, endpoint=False):
                out.append(p[i] * (1 - t) + p[i + 1] * t)
        out.append(p[-1])
        o = np.array(out, np.float32)
        if jit > 0 and len(o) > 2:
            j = cv2.GaussianBlur(self.rng.normal(0, 1, (len(o), 1, 2)).astype(np.float32), (1, 0), 0, sigmaY=2.2)[:, 0, :]
            o += j * jit * 2.4
        return (o * self.ss).astype(np.int32)

    def line(self, pts, color, width=5.0, jit=1.0):
        m = np.zeros((self.h * self.ss, self.w * self.ss), np.uint8)
        cv2.polylines(m, [self._pts(pts, jit)], False, 255, max(1, int(width * self.ss)), cv2.LINE_AA)
        self.layers.append((m, color, False))

    def arc(self, cx, cy, rx, ry, a0, a1, color, width=5.0, jit=1.0, n=40):
        self.line([(cx + rx * math.cos(math.radians(a)), cy + ry * math.sin(math.radians(a))) for a in np.linspace(a0, a1, n)],
                  color, width, jit)

    def fill(self, pts, color, jit=1.0):
        m = np.zeros((self.h * self.ss, self.w * self.ss), np.uint8)
        cv2.fillPoly(m, [self._pts(list(pts) + [pts[0]], jit)], 255, cv2.LINE_AA)
        self.layers.append((m, color, True))

    def blob(self, cx, cy, rx, ry, color, jit=1.0, n=28):
        self.fill([(cx + rx * math.cos(t), cy + ry * math.sin(t)) for t in np.linspace(0, 2 * math.pi, n, endpoint=False)], color, jit)

    def render(self):
        h, w, rng = self.h, self.w, self.rng
        out = np.zeros((h, w, 3), np.float32)
        out[:] = np.array(PAPER, np.float32)
        alpha = np.zeros((h, w), np.float32)
        for m, color, filled in self.layers:
            a = cv2.resize(m, (w, h), interpolation=cv2.INTER_AREA).astype(np.float32) / 255
            sil = cv2.dilate(a, np.ones((3, 3), np.uint8))  # 매끈한 모양 (알파용)
            if filled:
                ht = np.clip(hatch((h, w), rng, float(rng.uniform(-55, -20)), 28) * 0.8 + hatch((h, w), rng, -10, 20, 0.42) * 0.4, 0, 1)
                a = wobble(a, rng, 1.8, 12) * (0.34 + 0.66 * ht) * tooth((h, w), rng, 0.4)
            else:
                a = np.clip(a * 1.15, 0, 1) * (0.8 + 0.2 * _noise((h, w), rng, 1.2)) * tooth((h, w), rng, 0.45)
            out = out * (1 - a[..., None]) + np.array(color, np.float32) * a[..., None]
            alpha = np.maximum(alpha, np.clip(cv2.GaussianBlur(sil, (0, 0), 0.9) * 2.0, 0, 1))
        return np.dstack([np.clip(out, 0, 255), np.clip(alpha, 0, 1) * 255]).astype(np.uint8)


# ───────────────────────── 직접 그리는 것들 ─────────────────────────

INK = (58, 40, 30)
SKIN = (250, 214, 180)


def draw_owner(reach, seed):
    """주인: 아이가 그린 사람 (동그란 얼굴 · 세모 옷 · 막대 팔다리). reach 면 왼쪽으로 손을 뻗음(쓰다듬기)"""
    p = Pen(170, 260, seed)
    shirt = (104, 160, 226)
    p.fill([(60, 118), (112, 118), (126, 196), (46, 196)], shirt, 1.2)       # 옷
    p.line([(60, 118), (112, 118), (126, 196), (46, 196), (60, 118)], INK, 4.5)
    p.line([(70, 196), (66, 246), (52, 248)], INK, 4.5)                        # 다리
    p.line([(102, 196), (106, 246), (120, 248)], INK, 4.5)
    if reach:
        p.line([(62, 132), (30, 150), (6, 140)], INK, 4.5)                      # 뻗은 팔
        p.line([(110, 132), (136, 166), (140, 186)], INK, 4.5)
    else:
        p.line([(62, 132), (34, 160), (28, 182)], INK, 4.5)
        p.line([(110, 130), (140, 104), (150, 78)], INK, 4.5)                   # 흔드는 팔
        p.line([(156, 62), (160, 54)], INK, 3.5, 0.3)
        p.line([(164, 74), (170, 70)], INK, 3.5, 0.3)
    p.blob(86, 72, 40, 40, SKIN, 1.0)                                          # 얼굴
    p.arc(86, 72, 40, 40, -100, 265, INK, 4.5, 0.9)
    p.fill([(48, 60), (58, 34), (86, 26), (116, 36), (124, 62), (104, 46), (84, 50), (64, 46)], (74, 52, 40), 1.2)  # 머리카락
    p.blob(72, 76, 4, 5, INK, 0.2, 10)                                         # 눈
    p.blob(100, 76, 4, 5, INK, 0.2, 10)
    p.arc(86, 86, 14, 10, 20, 160, (214, 72, 62), 4, 0.5, 14)                  # 웃는 입
    p.blob(60, 90, 7, 5, (247, 170, 160), 0.6, 10)                             # 볼
    p.blob(112, 90, 7, 5, (247, 170, 160), 0.6, 10)
    return p.render()


def draw_tub(seed):
    """욕조: 얼굴 스티커를 위에 올려서 씀"""
    p = Pen(280, 150, seed)
    p.fill([(22, 44), (258, 44), (240, 124), (40, 124)], (196, 226, 244), 1.3)
    p.line([(10, 44), (270, 44)], INK, 5.5)
    p.line([(22, 46), (40, 124), (240, 124), (258, 46)], INK, 5)
    p.line([(58, 126), (50, 144)], INK, 5, 0.4)
    p.line([(222, 126), (230, 144)], INK, 5, 0.4)
    for cx, cy, r in ((48, 30, 15), (78, 22, 11), (214, 28, 16), (240, 20, 10), (186, 18, 9)):  # 거품
        p.arc(cx, cy, r, r, 0, 350, (104, 160, 226), 3.5, 0.5, 20)
    return p.render()


def draw_bubbles(seed):
    p = Pen(150, 120, seed)
    for cx, cy, r in ((36, 78, 26), (88, 40, 20), (116, 88, 15), (58, 24, 11)):
        p.arc(cx, cy, r, r, 10, 355, (104, 160, 226), 3.5, 0.6, 22)
        p.arc(cx - r * 0.3, cy - r * 0.3, r * 0.35, r * 0.35, 190, 280, (104, 160, 226), 3, 0.2, 8)
    return p.render()


def draw_ball(seed):
    p = Pen(96, 96, seed)
    p.blob(48, 48, 38, 38, (240, 96, 84), 0.9)
    p.arc(48, 48, 38, 38, -30, 335, INK, 4.5, 0.8)
    p.arc(48, 86, 44, 44, 218, 322, INK, 4, 0.5, 16)
    p.arc(48, 10, 44, 44, 38, 142, INK, 4, 0.5, 16)
    return p.render()


def draw_snow(seed):
    """눈 오는 하늘: 흰 종이에서는 눈이 안 보여서 아이들처럼 하늘색 동그라미로"""
    p = Pen(260, 150, seed)
    rng = np.random.default_rng(seed)
    for _ in range(13):
        cx, cy, r = rng.uniform(14, 246), rng.uniform(14, 136), rng.uniform(6, 10)
        p.arc(cx, cy, r, r, 0, 350, (120, 170, 226), 3.2, 0.4, 14)
    return p.render()


def draw_ring(seed):
    """기분 칸에 치는 빨간 동그라미 (끝이 안 맞는 손 동그라미)"""
    p = Pen(120, 112, seed)
    p.arc(60, 57, 50, 46, -70, 310, (226, 62, 52), 4.5, 1.1, 46)
    return p.render()


def draw_moon(seed):
    """초승달 (이불 덮고 잔 날의 밤하늘)"""
    p = Pen(96, 96, seed)
    out = [(44 + 36 * math.cos(math.radians(a)), 48 + 36 * math.sin(math.radians(a))) for a in np.linspace(50, 310, 26)]
    inn = [(66 + 27.6 * math.cos(math.radians(a)), 48 + 27.6 * math.sin(math.radians(a))) for a in np.linspace(272, 88, 18)]
    p.fill(out + inn, (250, 212, 80), 0.6)
    p.line(out + inn + [out[0]], INK, 4.2, 0.6)
    return p.render()


def draw_blanket(seed):
    """조각 이불: 자는 우땅이 위에 덮음"""
    p = Pen(200, 112, seed)
    shape = [(14, 30), (60, 14), (120, 12), (184, 22), (192, 66), (186, 98), (120, 103), (50, 100), (10, 94), (8, 60)]
    p.fill(shape, (250, 176, 186), 1.2)
    for a, b in (((70, 16), (66, 99)), ((130, 14), (128, 101)), ((12, 57), (190, 53))):
        p.line([a, b], (226, 104, 124), 3.4, 0.6)
    p.line(shape + [shape[0]], INK, 4.5, 0.9)
    return p.render()


def draw_floor(seed):
    """방바닥 선 (집 안 그림)"""
    p = Pen(480, 16, seed)
    p.line([(6, 8), (120, 7), (240, 9), (360, 7), (474, 8)], (150, 108, 78), 4.5, 0.9)
    return p.render()


def draw_window(seed):
    """창문 (집 안 그림)"""
    p = Pen(124, 124, seed)
    p.fill([(16, 16), (108, 16), (108, 108), (16, 108)], (186, 222, 244), 1.2)
    p.line([(14, 14), (110, 14), (110, 110), (14, 110), (14, 14)], INK, 4.8, 0.8)
    p.line([(62, 16), (62, 108)], INK, 4, 0.5)
    p.line([(16, 62), (108, 62)], INK, 4, 0.5)
    return p.render()


def draw_leaf(seed):
    """낙엽 (가을 날씨)"""
    p = Pen(76, 76, seed)
    shape = [(22, 56), (18, 40), (26, 22), (44, 12), (62, 10), (62, 28), (54, 46), (38, 56)]
    p.fill(shape, (240, 140, 56), 0.9)
    p.line([(24, 54), (58, 14)], (184, 86, 40), 3, 0.4)
    p.line(shape + [shape[0]], INK, 4, 0.7)
    p.line([(22, 56), (12, 68)], INK, 4, 0.3)
    return p.render()


def draw_stamp(seed, font_path):
    """참 잘했어요 도장 (빨간 잉크가 덜 묻은 느낌)"""
    n = 168
    im = Image.new("L", (n * 3, n * 3), 0)
    d = ImageDraw.Draw(im)
    c = n * 3 // 2
    d.ellipse((12, 12, n * 3 - 12, n * 3 - 12), outline=255, width=16)
    d.ellipse((36, 36, n * 3 - 36, n * 3 - 36), outline=255, width=5)
    try:
        f1, f2 = ImageFont.truetype(str(font_path), 150), ImageFont.truetype(str(font_path), 132)
    except OSError:
        f1 = f2 = ImageFont.load_default()
    for txt, f, y in (("참", f1, c - 150), ("잘했어요", f2, c - 10)):
        box = d.textbbox((0, 0), txt, font=f)
        for dx in (-2, 0, 2):  # 손글씨체가 가늘어서 도장답게 두껍게
            for dy in (-2, 0, 2):
                d.text((c - (box[2] + box[0]) / 2 + dx, y + dy), txt, font=f, fill=255)
    for k in range(5):  # 아래 별
        a0 = -math.pi / 2 + k * 2 * math.pi / 5
        pts = []
        for j in range(10):
            r = 34 if j % 2 == 0 else 14
            a = a0 + j * math.pi / 5
            pts.append((c + r * math.cos(a), c + 168 + r * math.sin(a)))
        if k == 0:
            d.polygon(pts, fill=255)
    m = np.array(im.rotate(-13, resample=Image.BICUBIC).resize((n, n), Image.LANCZOS), np.float32) / 255
    rng = np.random.default_rng(seed)
    m = m * (0.55 + 0.45 * _noise((n, n), rng, 6)) * tooth((n, n), rng, 0.6)
    out = np.zeros((n, n, 4), np.float32)
    out[..., :3] = (226, 62, 52)
    out[..., 3] = np.clip(m * 0.92, 0, 1) * 255
    return out.astype(np.uint8)


def drawn(font_path):
    return {
        "sky": scribble(480, 172, (168, 214, 244), 3, -28, 0.9, 16),
        "night": scribble(480, 150, (74, 90, 156), 5, -28, 0.96, 16),
        "grass": scribble(480, 72, (142, 204, 112), 4, -62, 0.95, 11, bottom=False),
        "owner_a": draw_owner(False, 11),
        "owner_b": draw_owner(True, 12),
        "tub": draw_tub(13),
        "bubbles": draw_bubbles(14),
        "ball": draw_ball(15),
        "snow": draw_snow(16),
        "ring": draw_ring(17),
        "moon": draw_moon(19),
        "blanket": draw_blanket(20),
        "floor": draw_floor(21),
        "window": draw_window(22),
        "leaf": draw_leaf(23),
        "stamp": draw_stamp(18, font_path),
    }


# ───────────────────────── 한 장에 모으기 ─────────────────────────

def pieces(font_path):
    out = {}
    for i, (name, hh) in enumerate(SIZES.items()):
        im = Image.open(SRC / f"{name}.png").convert("RGBA")
        im = im.resize((max(1, round(im.width * hh / im.height)), hh), Image.LANCZOS)
        out[name] = crayonize(np.array(im), seed=100 + i)
    out.update(drawn(font_path))
    return out


def pack(sprites, width=ATLAS_W, gap=2):
    """선반 채우기: 키 큰 것부터 줄을 채움. 이름 → [x, y, w, h]"""
    order = sorted(sprites, key=lambda n: (-sprites[n].shape[0], n))
    x = y = row = 0
    rects = {}
    for n in order:
        h, w = sprites[n].shape[:2]
        if x + w > width:
            x, y, row = 0, y + row + gap, 0
        rects[n] = [x, y, w, h]
        x += w + gap
        row = max(row, h)
    H = y + row
    atlas = np.zeros((H, width, 4), np.uint8)
    for n, (x, y, w, h) in rects.items():
        atlas[y:y + h, x:x + w] = sprites[n]
    return atlas, rects


def main():
    font = OUT / "hand.woff"  # tools/diary_font.py 가 만든 손글씨체 (도장 글씨)
    sp = pieces(font)
    atlas, rects = pack(sp)
    OUT.mkdir(parents=True, exist_ok=True)
    Image.fromarray(atlas).save(OUT / "art.webp", "WEBP", quality=QUALITY, alpha_quality=60, method=6)
    meta = {"w": atlas.shape[1], "h": atlas.shape[0], "s": dict(sorted(rects.items()))}
    (OUT / "art.json").write_text(json.dumps(meta, separators=(",", ":")) + "\n", encoding="utf-8")
    print(f"diary art: {len(rects)}조각 {atlas.shape[1]}x{atlas.shape[0]} → pc/diary/art.webp {(OUT / 'art.webp').stat().st_size // 1024} KB")
    if len(sys.argv) > 1 and sys.argv[1] == "preview":
        bg = Image.new("RGBA", (atlas.shape[1], atlas.shape[0]), PAPER + (255,))
        bg.alpha_composite(Image.open(OUT / "art.webp").convert("RGBA"))
        bg.convert("RGB").save(ROOT / "preview_diary_art.png")
        print("preview: preview_diary_art.png")


if __name__ == "__main__":
    main()
