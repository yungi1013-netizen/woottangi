package com.woottangi.pet;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;

/** 새 버전 알림의 계산 부분 (안드로이드 없이 PC 의 java 로 테스트). PC 의 update.go 와 같은 규칙 */
public final class UpdateInfo {
    /** 확인 간격 (하루에 한 번쯤) · 못 읽었을 때 다시 볼 때까지 */
    public static final long EVERY = 20 * 3600_000L, RETRY = 3 * 3600_000L;
    public static final int NOTE_MAX = 90;

    private UpdateInfo() { }

    /** 올라온 빌드 번호가 말이 되는지: 빌드 번호 = 만든 시각을 10분 단위로 센 숫자 (아직 오지 않은 날짜면 잘못된 값) */
    public static boolean validBuild(long build, long nowMs) {
        return build > 0 && build <= nowMs / 600_000L + 144;
    }

    /** 지금 확인할 때인지. last = 마지막으로 확인한 때 (0 = 아직 없음), retryAt = 실패해서 미뤄 둔 때 */
    public static boolean due(long nowMs, long last, long retryAt) {
        if (nowMs < retryAt) return false;
        return last <= 0 || last > nowMs || nowMs - last >= EVERY;
    }

    /** 소식 글 다듬기: 한 줄로, 너무 길면 자름 */
    public static String cleanNotes(String s) {
        if (s == null) return "";
        StringBuilder b = new StringBuilder();
        boolean gap = false;
        for (int i = 0; i < s.length(); ) {
            int c = s.codePointAt(i);
            i += Character.charCount(c);
            if (Character.isISOControl(c) || c == 0x2028 || c == 0x2029) { gap = b.length() > 0; continue; }
            if (gap) { b.append(' '); gap = false; }
            b.appendCodePoint(c);
        }
        String t = b.toString().trim();
        if (t.codePointCount(0, t.length()) > NOTE_MAX) t = t.substring(0, t.offsetByCodePoints(0, NOTE_MAX)) + "…";
        return t;
    }

    /** 빌드 번호 → 만든 날짜 */
    public static String date(long build) {
        return new SimpleDateFormat("yyyy.MM.dd", Locale.KOREA).format(new Date(build * 600_000L));
    }
}
