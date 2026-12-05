"""그림일기 손글씨체 만들기 — 나눔손글씨 펜에서 쓸 글자만 골라 작게

우땅이가 직접 쓴 것 같은 일기 글씨에 씁니다 (수첩 · 휴대폰 웹).
나눔손글씨 펜(Nanum Pen Script, 네이버)은 SIL Open Font License 1.1 글꼴이라 고쳐서 같이 배포할 수 있고,
고친 글꼴은 원래 이름(Nanum…)을 쓸 수 없어서 이름을 "Woottangi Diary Hand" 로 바꿉니다. (pc/diary/FONT-LICENSE.txt)

    python tools/diary_font.py [NanumPen.ttf 경로]     # pc/diary/hand.woff

글자: 한글 2,350자(KS X 1001) + 영문 · 숫자 · 문장 부호. 여기 없는 글자는 기기 글꼴로 보입니다.
원본 글꼴이 없으면 저장소에 있는 pc/diary/hand.woff 를 그대로 씁니다 (다시 만들 필요 없음).
"""
import os
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "pc" / "diary"
FAMILY = "Woottangi Diary Hand"
NOTICE = ("Copyright (c) 2010, NHN Corporation (http://www.nhncorp.com), with Reserved Font Name Nanum, Naver Nanum, NanumGothic, "
          "Naver NanumGothic, NanumMyeongjo, Naver NanumMyeongjo, NanumBrush, Naver NanumBrush, NanumPen, Naver NanumPen. "
          "Modified Version (subset, renamed) of Nanum Pen Script for the Woottangi diary.")
LICENSE = "This Font Software is licensed under the SIL Open Font License, Version 1.1. http://scripts.sil.org/OFL"


def chars():
    s = {chr(c) for c in range(0x20, 0x7F)}
    for c in range(0xAC00, 0xD7A4):  # KS X 1001 에 있는 한글 2,350자
        try:
            if len(chr(c).encode("euc_kr")) == 2:  # 2바이트면 KS X 1001 글자 (나머지는 8바이트 조합으로 나옴)
                s.add(chr(c))
        except UnicodeEncodeError:
            pass
    s.update(chr(c) for c in range(0x3131, 0x3164))  # ㄱ…ㅣ (ㅋㅋ ㅎㅎ)
    s.update("…·‘’“”~♥♡★☆○●△▲□■※→←↑↓×÷°")
    return "".join(sorted(s))


def find_source():
    if len(sys.argv) > 1:
        return Path(sys.argv[1])
    for d in (os.path.join(os.environ.get("WINDIR", r"C:\Windows"), "Fonts"),
              os.path.join(os.environ.get("LOCALAPPDATA", ""), r"Microsoft\Windows\Fonts"),
              "/usr/share/fonts/truetype/nanum", "/Library/Fonts", os.path.expanduser("~/Library/Fonts")):
        for n in ("NanumPen.ttf", "NanumPenScript-Regular.ttf"):
            p = Path(d) / n
            if p.is_file():
                return p
    return None


def main():
    from fontTools import subset
    from fontTools.ttLib import TTFont
    src = find_source()
    if not src or not src.is_file():
        print("! 나눔손글씨 펜(NanumPen.ttf)을 못 찾음 — 저장소의 pc/diary/hand.woff 를 그대로 씁니다")
        return
    opt = subset.Options()
    opt.layout_features = []      # 손글씨체라 합자 · 자간 조정 표는 뺌 (크기 줄이기)
    opt.hinting = False
    opt.name_IDs = [0, 1, 2, 3, 4, 5, 6]
    opt.notdef_outline = True
    opt.glyph_names = False
    font = TTFont(str(src))
    sub = subset.Subsetter(opt)
    sub.populate(text=chars())
    sub.subset(font)
    name = font["name"]
    name.names = [n for n in name.names if n.platformID == 3]
    for nid, val in ((0, NOTICE), (1, FAMILY), (2, "Regular"), (3, FAMILY + " 1.0"), (4, FAMILY), (6, "WoottangiDiaryHand"),
                     (13, LICENSE), (14, "http://scripts.sil.org/OFL")):
        name.setName(val, nid, 3, 1, 0x409)
    OUT.mkdir(parents=True, exist_ok=True)
    font.flavor = "woff"
    font.save(str(OUT / "hand.woff"))
    print(f"diary font: {len(font.getBestCmap())}자 → pc/diary/hand.woff {(OUT / 'hand.woff').stat().st_size // 1024} KB")


if __name__ == "__main__":
    main()
