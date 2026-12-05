"""version.json (저장소 맨 위) — 우땅이의 "새 버전 알림"이 읽는 파일

    {
      "notes": "이번에 새로워진 점 한 줄 (말풍선·앱 화면에 그대로 나옴, 90자까지)",
      "pc":      {"version": "1.2", "build": 2975123},
      "android": {"version": "1.2", "build": 2975124}
    }

build 는 만든 시각을 10분 단위로 센 숫자 (폰 앱의 버전 코드와 같음).
배포용 빌드(python build.py setup · python tools/build_android.py)가 자기 칸의 build 만 고쳐 씁니다.
notes 는 손으로 고칩니다 (빌드가 건드리지 않음).

릴리스할 때: 새로 만든 파일을 GitHub 릴리스에 올리고, 고쳐진 version.json 을 main 에 올리면
그때부터 예전 빌드를 쓰는 사람들에게 알림이 갑니다. (version.json 을 올리지 않으면 알림은 가지 않음)
"""
import json
import time
from pathlib import Path

FILE = Path(__file__).resolve().parent.parent / "version.json"


def build_number():
    """빌드 번호: 10분 단위 시각 (빌드할 때마다 커짐)"""
    return int(time.time() // 600)


def bump(kind, build, version):
    """kind('pc' · 'android') 칸의 빌드 번호를 고쳐 씀"""
    try:
        d = json.loads(FILE.read_text(encoding="utf-8"))
        if not isinstance(d, dict):
            d = {}
    except (OSError, ValueError):
        d = {}
    out = {"notes": str(d.get("notes", ""))}
    for k in ("pc", "android"):
        if isinstance(d.get(k), dict):
            out[k] = d[k]
    out[kind] = {"version": str(version), "build": int(build)}
    FILE.write_text(json.dumps(out, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"version.json: {kind} 빌드 {build}")
