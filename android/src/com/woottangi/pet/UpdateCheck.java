package com.woottangi.pet;

import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageInfo;
import android.net.Uri;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.widget.Toast;

import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;

/**
 * 새 버전 알림 (PC 의 update.go 와 같은 방식)
 *
 *  - 버전 이름은 그대로 두고 버전 코드(만든 시각을 10분 단위로 센 숫자)로 새 빌드를 알아봄
 *  - 하루에 한 번쯤 저장소의 작은 글 파일(version.json) 하나를 읽어 옴 (GET 한 번, 보내는 정보 없음).
 *    인터넷이 안 되면 조용히 넘어가고 나중에 다시 봄
 *  - 새 빌드가 있으면 우땅이가 한 번 말해 주고, 앱 첫 화면에 "새 버전 받으러 가기"가 생김
 *  - 파일을 받아 오거나 설치하지 않음: 버튼은 브라우저로 받는 곳을 열 뿐이고 주소는 앱 안에 고정
 *  - 앱 첫 화면의 "새 버전 알림"에서 끌 수 있음
 *
 * 저장 (SharedPreferences "woottangi" 에 새 키만 추가)
 *   upd_off(int 1=끔) · upd_at(long 마지막 확인) · upd_new(long 올라와 있는 새 빌드) · upd_notes(String) · upd_told(long 말해 준 빌드)
 */
final class UpdateCheck {
    static final String MANIFEST = "https://raw.githubusercontent.com/yungi1013-netizen/woottangi/main/version.json";
    static final String PAGE = "https://github.com/yungi1013-netizen/woottangi/releases/latest";

    private static long mine = -1;      // 내 빌드 번호 (한 번만 읽음)
    private static volatile boolean busy;
    private static long retryAt;        // 못 읽었으면 이때까지 쉼
    private static long nextLook;       // 화면 위 우땅이가 다음에 들여다볼 때

    private UpdateCheck() { }

    static long myBuild(Context c) {
        if (mine < 0) {
            try {
                PackageInfo pi = c.getPackageManager().getPackageInfo(c.getPackageName(), 0);
                mine = Build.VERSION.SDK_INT >= 28 ? pi.getLongVersionCode() : pi.versionCode;
            } catch (Exception e) { mine = 0; }
        }
        return mine;
    }

    static boolean enabled(PrefStore st) { return st.getInt("upd_off", 0) == 0; }

    /** 올라와 있는 새 빌드 (없으면 0) */
    static long newBuild(Context c, PrefStore st) {
        long b = st.getLong("upd_new", 0);
        return b > myBuild(c) && myBuild(c) > 0 ? b : 0;
    }

    /** 때가 됐으면 뒤에서 확인 (결과는 저장만 함: 화면은 저장된 값을 보고 그림) */
    static void maybeCheck(Context ctx) {
        final Context c = ctx.getApplicationContext();
        final PrefStore st = new PrefStore(c);
        final long my = myBuild(c), now = System.currentTimeMillis();
        if (my <= 0 || busy || !enabled(st) || !UpdateInfo.due(now, st.getLong("upd_at", 0), retryAt)) return;
        busy = true;
        new Thread(() -> {
            long b = 0;
            String n = "";
            try {
                JSONObject o = new JSONObject(fetch());
                b = o.getJSONObject("android").getLong("build");
                n = UpdateInfo.cleanNotes(o.optString("notes", ""));
            } catch (Exception e) { b = 0; }
            final long build = b;
            final String notes = n;
            new Handler(Looper.getMainLooper()).post(() -> {
                busy = false;
                long t = System.currentTimeMillis();
                if (!UpdateInfo.validBuild(build, t)) { retryAt = t + UpdateInfo.RETRY; return; }
                st.put("upd_at", t);
                st.put("upd_new", build > my ? build : 0L);
                if (build > my) st.put("upd_notes", notes);
                st.commit();
                nextLook = 0; // 우땅이가 곧 말해 주도록
            });
        }).start();
    }

    private static String fetch() throws Exception {
        HttpURLConnection con = (HttpURLConnection) new URL(MANIFEST).openConnection();
        try {
            con.setConnectTimeout(10000);
            con.setReadTimeout(10000);
            con.setInstanceFollowRedirects(false); // 다른 주소로 넘기는 응답은 따라가지 않음
            con.setRequestProperty("User-Agent", "Woottangi");
            if (con.getResponseCode() != 200) throw new Exception("status " + con.getResponseCode());
            try (InputStream in = con.getInputStream()) {
                ByteArrayOutputStream bo = new ByteArrayOutputStream();
                byte[] buf = new byte[4096];
                int r;
                while ((r = in.read(buf)) > 0 && bo.size() < 64 * 1024) bo.write(buf, 0, r);
                return new String(bo.toByteArray(), StandardCharsets.UTF_8);
            }
        } finally { con.disconnect(); }
    }

    /** 화면 위 우땅이가 나올 때: 인사가 끝난 뒤에 들여다보도록 */
    static void onPetShown(long now) { nextLook = Math.max(nextLook, now + 60_000L); }

    /** 화면 위 우땅이가 1초마다 부름 (대부분 바로 돌아감): 확인할 때가 됐나 · 새 빌드를 아직 말 안 했나 */
    static void petTick(PetService s, long now) {
        if (now < nextLook) return;
        nextLook = now + 10 * 60_000L;
        if (!enabled(s.store)) return;
        long nb = newBuild(s, s.store);
        if (nb > 0 && nb > s.store.getLong("upd_told", 0)) { // 같은 빌드는 한 번만
            if (s.bubbleOn || s.pet.sayText != null || s.menu != null) { nextLook = now + 20_000L; return; } // 말하는 중이면 조금 이따
            String notes = s.store.getString("upd_notes", "");
            s.pet.say("새 우땅이가 나왔어! (" + UpdateInfo.date(nb) + ")" + (notes.isEmpty() ? "" : "\n" + notes)
                    + "\n우땅이 앱을 열어서 받아 줘!", 7);
            s.store.put("upd_told", nb);
            s.store.commit();
            return;
        }
        maybeCheck(s);
    }

    /** 받는 곳(GitHub 릴리스)을 브라우저로 열기. 받고 설치하는 것은 사용자가 직접 */
    static void openPage(Context c) {
        try {
            c.startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(PAGE)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
        } catch (Exception e) {
            Toast.makeText(c, "브라우저를 열지 못했어요", Toast.LENGTH_SHORT).show();
        }
    }
}
