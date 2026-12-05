/* 우땅이 그림일기 — 일기장 한 쪽을 크레파스 그림 + 손글씨로 그리기 (PC 수첩 · 휴대폰 웹이 같이 씀)

   WooDiary.mount(칸, 일기들, { owner, art, font, map })
     일기   { d: "2026-12-05", t: "일기 글", m: 기분(0 슬픔 ~ 3 최고), r: 그날 기록 {min,pet,snack,play,bath,tuck,focus,throw,lv,w,ev,fr} }
     owner  주인 이름 (그림 속 이름표)
     art    그림 조각 한 장 (art.webp · tools/diary_art.py 가 만듦)
     map    조각 위치 (art.json)
     font   손글씨체 (hand.woff · tools/diary_font.py 가 만듦)

   그림은 그날 한 일 가운데 하나를 골라 그림 (날짜로 고정된 무작위 → 다시 열어도 같은 그림).
   화면에 보일 때가 된 쪽만 그림과 글을 채움 (30쪽을 한꺼번에 그리지 않음).
   WooDiary.unmount(칸) 은 그려 둔 쪽을 비움. */
var WooDiary = (function () {
  "use strict";
  var BW = 500, BH = 300, G = 268; // 그림 칸 좌표: 가로 · 세로 · 땅(발) 높이
  var M = null;                    // 조각 위치 { w, h, s: { 이름: [x, y, w, h] } }
  var FACES = ["face_cry", "face_ok", "face_smile", "face_laugh"]; // 기분 0 ~ 3
  var roots = [];

  function esc(t) { return String(t).replace(/[&<>"]/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]; }); }
  function pc(v) { return (v * 100).toFixed(2) + "%"; }

  // 날짜로 고정된 무작위: f(n) → 0 ~ n-1
  function dice(seed) {
    var h = 2166136261;
    for (var i = 0; i < seed.length; i++) h = Math.imul(h ^ seed.charCodeAt(i), 16777619) >>> 0;
    return function (n) { h = (Math.imul(h, 1103515245) + 12345) >>> 0; return (h >>> 8) % n; };
  }

  // 그날 그림으로 그릴 일 고르기: 특별한 일일수록 잘 뽑힘
  function topicOf(r, rnd) {
    var a = [];
    var add = function (k, w) { if (w > 0) a.push([k, w]); };
    add("friend", r.fr ? 5 : 0); add("bath", r.bath ? 4 : 0); add("throw", r.throw ? 4 : 0); add("lv", r.lv ? 4 : 0);
    add("tuck", r.tuck ? 3 : 0); add("focus", r.focus ? 3 : 0);
    add("play", r.play ? 2 + Math.min(r.play, 3) : 0); add("snack", r.snack ? 2 + Math.min(r.snack, 3) : 0);
    add("pet", r.pet ? 1 + Math.min(Math.floor(r.pet / 4), 4) : 0);
    a.sort(function (x, y) { return y[1] - x[1]; });
    var snowy = r.w === "snow" || r.w === "xmas";
    if (r.ev) return snowy ? "snow" : "party";
    if (!r.min && a.length < 2) return "lonely"; // 거의 못 본 날 (글도 "잠깐밖에 못 봤다…")
    if (!a.length) return snowy ? "snow" : r.min >= 60 ? "happy" : "short";
    if (snowy && rnd(3) === 0) return "snow";
    return a[rnd(Math.min(a.length, 3))][0];
  }

  // 그림 한 장 (조각을 놓는 순서 = 그리는 순서, 나중 것이 위)
  function scene(e, owner) {
    var r = e.r || {}, rnd = dice(e.d), out = [];
    var put = function (n, cx, by, s, o) { // 조각 이름 · 가운데 x · 바닥 y · 크기 배율
      var q = M.s[n];
      if (!q) return;
      o = o || {};
      var w = q[2] * s, h = o.h || q[3] * s;
      var st = "left:" + pc((cx - w / 2) / BW) + ";top:" + pc((by - h) / BH) + ";width:" + pc(w / BW);
      if (o.h) st += ";aspect-ratio:" + Math.round(w) + "/" + Math.round(h);
      if (o.r || o.f) st += ";transform:" + (o.r ? "rotate(" + o.r + "deg)" : "") + (o.f ? " scaleX(-1)" : "");
      out.push('<i class="wd-s n-' + n + (o.c ? " " + o.c : "") + '" style="' + st + '"></i>');
    };
    var say = function (t, x, y, o) { // 손글씨 이름표
      o = o || {};
      out.push('<b class="wd-l' + (o.c ? " " + o.c : "") + '" style="left:' + pc(x / BW) + ";top:" + pc(y / BH) +
        (o.size ? ";font-size:calc(var(--u)*" + o.size + ")" : "") + (o.r ? ";transform:translate(-50%,-50%) rotate(" + o.r + "deg)" : "") + '">' + esc(t) + "</b>");
    };
    var full = BW / 480; // 하늘 · 풀밭 · 바닥 선을 그림 칸 가로에 꽉 채우는 배율
    var topic = topicOf(r, rnd), snowy = r.w === "snow" || r.w === "xmas";
    var bg = topic === "tuck" ? "night" : topic === "bath" || topic === "focus" ? "room" : snowy ? "snow" : topic === "lonely" ? "gloom" : "day";

    // ── 배경 ──
    if (bg === "day") {
      put("sky", 250, 112, full, { h: 112 });
      put("grass", 250, 300, full);
      if (topic === "short") put("suncloud", 430, 98, .6);
      else if (e.m >= 3 && rnd(3) === 0) put("rainbow", 78, 84, .62); // 무지개는 왼쪽 하늘에 (오른쪽은 주인 이름표 자리)
      else put("sun", 452, 84, .54);
      var deco = ["flower", "clover", "bush"];
      put(deco[rnd(3)], 24 + rnd(22), 293, .36, { r: rnd(20) - 10 });
      if (rnd(2)) put(deco[rnd(3)], 476 - rnd(18), 295, .34, { r: rnd(20) - 10 });
    } else if (bg === "night") {
      put("night", 250, 104, full, { h: 104 });
      put("moon", 428, 90, .72);
      put("star", 84, 66, .42, { r: 10 }); put("sparkle", 236, 58, .4); put("star", 330, 86, .3, { r: -12 });
      put("floor", 250, 290, full);
    } else if (bg === "room") {
      put("window", 440, 94, .62);
      put("floor", 250, 291, full);
    } else if (bg === "snow") {
      put("cloud", 96, 78, .7); put("cloud", 404, 66, .58, { f: 1 });
      put("snow", 140, 176, .85); put("snow", 372, 190, .85, { f: 1 });
      put("floor", 250, 291, full);
      if (topic !== "snow") put("snowman", 50, 286, .6);
    } else { // gloom: 혼자 있던 날
      put("cloud", 120, 92, .85); put("cloud", 372, 78, .7, { f: 1 });
      put("drop", 92, 140, .5); put("drop", 150, 160, .42); put("drop", 350, 128, .46); put("drop", 408, 150, .4);
      put("grass", 250, 300, full);
    }
    // 그날 본 날씨 쇼 (꽃잎 · 낙엽 · 비눗방울 …)
    var wx = { petal: ["flower"], leaf: ["leaf"], bubble: ["bubbles"], heart: ["heart"], confetti: ["star", "sparkle", "note1"], spooky: ["star", "sparkle"] }[r.w];
    if (wx && (bg === "day" || bg === "gloom")) {
      (r.ev ? [[40, 60], [66, 158], [316, 196], [236, 214], [128, 132]] : [[44, 70], [150, 48], [268, 74], [338, 40], [66, 158]]).forEach(function (p, i) {
        var n = wx[i % wx.length];
        put(n, p[0] + rnd(16), p[1] + rnd(14), n === "bubbles" || n === "leaf" ? .36 : .3, { r: rnd(50) - 25 });
      });
    }

    // ── 주인공 (우땅이) · 주인 ──
    var ow = r.min > 0 ? { p: "a", x: 398, y: 272, s: .7 } : null; // 주인: 같이 있던 날만
    var me = null;                                                // "나" 이름표 자리
    var k;
    switch (topic) {
      case "party":
        put("star", 62, 180, .5, { r: -14 }); put("sparkle", 300, 156, .45);
        put("me_party", 185, G, .74); me = [84, 132];
        break;
      case "snow":
        put("me_snow", 205, 276, .76); me = [84, 118];
        if (ow) { ow.x = 412; ow.y = 280; ow.s = .66; }
        break;
      case "friend":
        put("me_thumb", 140, G, .74); me = [62, 126];
        put("banana", 232, 264, .45);
        put("me_oops", 318, G, .62, { f: 1, c: "wd-pal" });
        put("flower", 334, 150, .3, { r: 12 });
        say("땅콩이", 322, 122, { r: 4 });
        if (ow) { ow.x = 438; ow.s = .56; }
        break;
      case "bath":
        put("face_yum", 235, 214, .9);
        put("tub", 235, 284, .95);
        put("bubbles", 338, 122, .52, { r: 8 }); put("drop", 112, 200, .5); put("sparkle", 150, 96, .4);
        me = [134, 140];
        if (ow) { ow.p = "b"; ow.x = 430; ow.y = 286; ow.s = .64; }
        break;
      case "tuck":
        put("me_sleep", 205, 270, 1);
        put("blanket", 262, 276, .9, { r: -3 });
        put("zz", 108, 132, .8, { r: -8 });
        if (ow) { ow.p = "b"; ow.x = 434; ow.y = 286; ow.s = .62; }
        break;
      case "snack":
        put("me_eat", 190, 272, .8); me = [96, 128];
        put("banana", 318, 270, .5, { r: 8 });
        if (r.snack >= 3) { put("banana_open", 62, 272, .5); put("peel", 300, 292, .4); } else put("peel", 60, 284, .45);
        if (ow) ow.x = 408;
        break;
      case "play":
        if (rnd(2)) {
          put("me_kick", 165, G, .76); me = [70, 118];
          put("wind", 262, 200, .5); put("ball", 320, 192, .56, { r: 20 });
          if (ow) { ow.x = 420; ow.s = .66; }
        } else {
          put("note1", 60, 152, .5, { r: -10 }); put("note2", 320, 144, .5, { r: 8 });
          put("me_cheer", 190, G, .72); me = [108, 112];
          if (ow) ow.x = 408;
        }
        break;
      case "pet":
        put(rnd(2) ? "me_shy" : "me_hehe", 158, G, .78); me = [62, 114];
        put("heart", 244, 104, .42, { r: 12 }); put("heart", 62, 190, .3, { r: -14 });
        if (r.pet >= 10) put("sparkle", 40, 240, .4);
        if (ow) { ow.p = "b"; ow.x = 326; ow.s = .74; }
        break;
      case "focus":
        put("me_read", 168, 284, .8); me = [76, 140];
        say("집중!", 292, 96, { c: "red", size: 28, r: -6 });
        if (ow) { ow.x = 368; ow.y = 286; ow.s = .7; }
        break;
      case "throw":
        put("cloud", 92, 100, .62); put("wind", 116, 172, .6);
        put("me_fly", 238, 178, .92, { r: -10 });
        say("슝~", 88, 206, { r: -8 });
        if (ow) { ow.x = 408; ow.s = .66; }
        break;
      case "lv":
        put("star", 70, 156, .5, { r: -12 }); put("star", 330, 96, .4, { r: 16 }); put("sparkle", 62, 236, .42);
        put("me_thumb", 185, G, .8); me = [96, 100];
        say("Lv." + r.lv, 304, 156, { c: "red", size: 34, r: -7 });
        if (ow) { ow.x = 412; ow.s = .66; }
        break;
      case "happy":
        k = ["me_walk", "me_hehe", "me_laugh"][rnd(3)];
        put(k, 185, G, k === "me_laugh" ? .9 : .8); me = [84, k === "me_laugh" ? 136 : 112];
        put("heart", 292, 158, .34, { r: 10 });
        break;
      case "short":
        put(rnd(2) ? "me_what" : "me_walk", 190, G, .78); me = [84, 116];
        if (ow) { ow.x = 404; ow.s = .64; }
        break;
      default: // lonely
        put(rnd(2) ? "me_cry" : "me_sigh", 250, 274, .88); me = [146, 198];
        put("umbrella", 408, 280, .55, { r: 24 });
        ow = null;
    }
    if (me) say("나", me[0], me[1], { r: -6 });
    if (ow) {
      put("owner_" + ow.p, ow.x, ow.y, ow.s);
      say(Array.from(owner || "주인님").slice(0, 6).join(""), ow.x - 14, ow.y - 260 * ow.s - 10, { r: 3 });
    }
    if (r.ev) { // 이벤트 날: 리본에 이름
      put("ribbon", 250, 96, 1.15);
      k = Array.from(r.ev).length;
      say(r.ev, 250, 49, { size: Math.min(26, Math.round(176 / (k * .62))) });
    }
    return out.join("");
  }

  // 글 → 원고지 칸 (한 칸에 한 글자 · 숫자는 두 개씩 · 줄 처음의 띄어쓰기는 뺌 · 문장 부호는 줄 처음에 안 옴 · 그림 글자는 크레파스 그림으로)
  var EMO = { "❄": "snowman", "🌸": "flower", "🫧": "bubbles", "🍁": "leaf", "🎉": "star",
    "💗": "heart", "🍬": "star", "✨": "sparkle", "♥": "heart", "🍌": "banana" };
  // keep: 비워 둘 칸 번호 (도장 자리). 글이 그 칸을 건너뛰어 다음 줄로 넘어감
  function cells(t, n, keep) {
    var a = Array.from(String(t || "")), out = [], i = 0;
    function at() { var p = out.length; while (keep && keep[p]) p++; return p; } // 다음 글자가 들어갈 칸
    function add(h) { while (keep && keep[out.length]) out.push("<b></b>"); out.push(h); }
    while (i < a.length) {
      var c = a[i++];
      if (c === "\uFE0F" || c === "\u200D") continue;
      if (c === " ") { if (at() % n) add("<b></b>"); continue; }
      if (EMO[c]) { add('<b><i class="wd-s n-' + EMO[c] + '"></i></b>'); continue; }
      if (c >= "0" && c <= "9" && a[i] >= "0" && a[i] <= "9") c += a[i++];
      else if (".,!?~…".indexOf(c) >= 0 && out.length && at() % n === 0 && /^<b>[^<]{1,2}<\/b>$/.test(out[out.length - 1])) {
        out[out.length - 1] = '<b class="w2">' + out[out.length - 1].slice(3, -4) + esc(c) + "</b>"; // 앞 글자 칸에 같이 씀
        continue;
      }
      add("<b>" + esc(c) + "</b>");
    }
    return out;
  }

  // 도장 자리: 원고지 맨 아래 오른쪽 SW칸 × SH줄. 글은 이 자리를 비켜 가서 도장이 글자를 덮지 않음
  var SW = 3, SH = 2;
  function seat(t, n, stamp) {
    var cs = cells(t, n), rows = Math.max(4, Math.ceil(cs.length / n));
    if (!stamp) return { cs: cs, rows: rows };
    for (; ; rows++) { // 자리를 비우고 다시 앉혀 보고, 넘치면 한 줄 더
      var keep = {};
      for (var r = rows - SH; r < rows; r++) for (var k = n - SW; k < n; k++) keep[r * n + k] = 1;
      cs = cells(t, n, keep);
      if (cs.length <= rows * n - SW) return { cs: cs, rows: rows };
    }
  }

  function shell(e, i, n, rows) {
    var d = new Date(e.d + "T00:00:00"), dt = esc(e.d), al = e.d;
    if (!isNaN(d)) {
      al = (d.getMonth() + 1) + "월 " + d.getDate() + "일";
      dt = (n >= 14 ? "<u>" + d.getFullYear() + "</u>년 " : "") + "<u>" + (d.getMonth() + 1) + "</u>월 <u>" + d.getDate() + "</u>일 <u>" + "일월화수목금토"[d.getDay()] + "</u>요일";
    }
    var md = "";
    for (var k = 3; k >= 0; k--) md += '<span class="wd-f"><i class="wd-s n-' + FACES[k] + '"></i>' + (k === e.m ? '<i class="wd-s n-ring"></i>' : "") + "</span>";
    return '<article class="wd-pg" data-i="' + i + '" aria-label="' + al + ' 그림일기"><div class="wd-hd"><div class="wd-dt">' + dt +
      '</div><div class="wd-md"><em>기분</em>' + md + '</div></div><div class="wd-pic" role="img" aria-label="우땅이가 그린 그림"></div>' +
      '<div class="wd-tx" style="height:calc(var(--c)*' + rows + ')"></div></article>';
  }

  function fill(root, pg) {
    var st = root._wd, i = +pg.getAttribute("data-i"), e = st.e[i];
    pg.children[1].innerHTML = scene(e, st.o.owner);
    pg.children[2].innerHTML = st.cells[i].join("") + (e.m >= 2 ? '<i class="wd-s n-stamp wd-st"></i>' : "");
  }

  // 스타일은 한 번만 (그림 조각 한 장 · 손글씨체 · 조각별 위치)
  function style(o) {
    if (document.getElementById("wd-style")) return;
    var css = '@font-face{font-family:"Woottangi Diary Hand";src:url(' + o.font + ') format("woff");font-display:swap}' +
      ".wd{--wd-ink:#3b322d;--wd-line:#f0b8a4;--wd-form:#cf8168;display:grid;gap:18px;justify-content:center;justify-items:center}" +
      '.wd-pg{box-sizing:content-box;width:calc(var(--c)*var(--n));padding:11px 12px 14px;background:#fffdf4;border:2px solid #2b1d16;border-radius:8px;box-shadow:2px 3px 0 #2b1d16;' +
      'color:var(--wd-ink);text-align:left;font-family:"Woottangi Diary Hand","Nanum Pen Script",cursive;font-weight:400}' +
      ".wd-hd,.wd-pic,.wd-tx{outline:1px solid var(--wd-line)}" +
      ".wd-hd{display:flex;justify-content:space-between;align-items:center;height:calc(var(--c)*1.5);padding:0 calc(var(--c)*.22)}" +
      '.wd-dt,.wd-md em{font:500 calc(var(--c)*.42)/1 "Malgun Gothic","Apple SD Gothic Neo",system-ui,sans-serif;font-style:normal;color:var(--wd-form);white-space:nowrap}' +
      '.wd-dt u{font:400 calc(var(--c)*1.04)/1 "Woottangi Diary Hand","Nanum Pen Script",cursive;color:var(--wd-ink);text-decoration:none;margin:0 1px 0 3px;vertical-align:-10%}' +
      ".wd-md{display:flex;align-items:center;gap:calc(var(--c)*var(--f)*.15)}.wd-md em{margin-right:calc(var(--c)*.08)}" +
      ".wd-f{position:relative;width:calc(var(--c)*var(--f));aspect-ratio:108/96}.wd-f .wd-s{left:0;top:0;width:100%}.wd-f .n-ring{left:-15%;top:-14%;width:130%}" +
      ".wd-pic{position:relative;aspect-ratio:5/3;overflow:hidden;--u:calc(var(--c)*var(--n)/500)}" +
      ".wd-s{position:absolute;display:block;background:url(" + o.art + ") no-repeat;pointer-events:none}" +
      ".wd-pal{filter:brightness(1.2) saturate(1.15)}" + // 땅콩이: 밝은 털
      ".wd-l{position:absolute;font-size:calc(var(--u)*28);line-height:1;white-space:nowrap;transform:translate(-50%,-50%);-webkit-text-stroke:calc(var(--u)*.7) currentColor}.wd-l.red{color:#d8443a}" +
      ".wd-tx{position:relative;isolation:isolate;display:grid;grid-template-columns:repeat(var(--n),var(--c));grid-auto-rows:var(--c);" +
      "background-image:linear-gradient(to right,var(--wd-line) 1px,transparent 1px),linear-gradient(to bottom,var(--wd-line) 1px,transparent 1px);background-size:var(--c) var(--c)}" +
      ".wd-tx b{font-weight:400;font-size:calc(var(--c)*.92);line-height:var(--c);text-align:center}" +
      ".wd-tx b:nth-child(3n+1){transform:translate(.4px,-.8px) rotate(-3deg)}.wd-tx b:nth-child(4n+2){transform:translate(-.6px,.8px) rotate(2.5deg)}" +
      ".wd-tx b:nth-child(7n+5){transform:translate(.8px,.4px) rotate(4deg) scale(.95)}.wd-tx b:nth-child(5n){transform:translateY(-1px) scale(1.05)}" +
      ".wd-tx b.w2{font-size:calc(var(--c)*.8);letter-spacing:-.06em}" +
      ".wd-tx b .wd-s{position:static;display:inline-block;width:72%;vertical-align:middle}" +
      // 도장: 비워 둔 3칸 × 2줄 안에 (아래로는 원고지 테두리에 살짝 걸침)
      ".wd-tx .wd-st{right:calc(var(--c)*.2);bottom:calc(var(--c)*-.3);width:calc(var(--c)*2.3);transform:rotate(-9deg);opacity:.85;mix-blend-mode:multiply}";
    for (var k in M.s) {
      var q = M.s[k];
      css += ".n-" + k + "{aspect-ratio:" + q[2] + "/" + q[3] + ";background-size:" + (M.w / q[2] * 100).toFixed(2) + "% " + (M.h / q[3] * 100).toFixed(2) + "%;background-position:" +
        (q[0] / (M.w - q[2]) * 100).toFixed(3) + "% " + (q[1] / (M.h - q[3]) * 100).toFixed(3) + "%}";
    }
    var el = document.createElement("style");
    el.id = "wd-style";
    el.textContent = css;
    document.head.appendChild(el);
  }

  // 스크롤되는 바로 위 칸 (없으면 화면)
  function scroller(el) {
    for (var p = el.parentElement; p && p !== document.body && p !== document.documentElement; p = p.parentElement) {
      var v = getComputedStyle(p).overflowY;
      if (v === "auto" || v === "scroll") return p;
    }
    return null;
  }

  // 칸 크기에 맞춰 원고지 칸 수 · 크기를 정하고 쪽을 그림 (칸 수가 그대로면 크기만 바꿈)
  function layout(root) {
    var st = root._wd, w = root.clientWidth || Math.min(window.innerWidth - 24, 528);
    var n = w >= 450 ? 16 : w >= 380 ? 14 : w >= 330 ? 12 : 10, c = Math.max(16, Math.floor((w - 28) / n));
    root.style.setProperty("--c", c + "px");
    root.style.setProperty("--n", n);
    root.style.setProperty("--f", n > 10 ? 1.02 : .84); // 좁은 화면: 기분 얼굴을 조금 작게
    if (n === st.n) return;
    st.n = n;
    if (st.io) st.io.disconnect();
    var html = "";
    st.cells = st.e.map(function (e, i) {
      var s = seat(e.t, n, e.m >= 2);
      html += shell(e, i, n, s.rows);
      return s.cs;
    });
    root.innerHTML = html;
    var io = st.io = "IntersectionObserver" in window ? new IntersectionObserver(function (es) {
      es.forEach(function (x) { if (x.isIntersecting) { io.unobserve(x.target); fill(root, x.target); } });
    }, { root: scroller(root), rootMargin: "600px 0px" }) : null;
    for (var i = 0; i < root.children.length; i++) {
      if (!io || i < 2) fill(root, root.children[i]); else io.observe(root.children[i]);
    }
  }

  var timer = 0;
  function onResize() {
    clearTimeout(timer);
    timer = setTimeout(function () {
      roots = roots.filter(function (r) { return r.isConnected && r._wd; });
      roots.forEach(layout);
    }, 150);
  }

  function mount(root, entries, o) {
    o = o || {};
    M = o.map;
    style(o);
    if (root._wd && root._wd.io) root._wd.io.disconnect();
    root.classList.add("wd");
    root._wd = { e: entries || [], o: o, n: 0, io: null, cells: [] };
    layout(root);
    if (roots.indexOf(root) < 0) roots.push(root);
    if (roots.length === 1) window.addEventListener("resize", onResize);
  }

  // 일기장을 닫을 때: 그려 둔 쪽을 비움 (휴대폰에서 메모리 아끼기)
  function unmount(root) {
    if (!root._wd) return;
    if (root._wd.io) root._wd.io.disconnect();
    root._wd = null;
    root.innerHTML = "";
    roots = roots.filter(function (r) { return r !== root; });
  }

  return { mount: mount, unmount: unmount, scene: scene, cells: cells, seat: seat, topicOf: topicOf };
})();
