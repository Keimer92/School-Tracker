package com.wails.app;

import android.content.Context;
import android.content.SharedPreferences;
import android.util.Base64;
import android.util.Log;

import org.json.JSONObject;

import java.security.SecureRandom;
import java.security.spec.KeySpec;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.PBEKeySpec;

/**
 * Bloqueo de la app con PIN o patrón.
 *
 * El secreto (PIN de 4 dígitos o secuencia de puntos del patrón) se guarda
 * como hash PBKDF2WithHmacSHA1 + sal aleatoria, en SharedPreferences privadas.
 * Nunca se guarda el secreto en claro. Tras 5 intentos fallidos se bloquea
 * temporalmente con backoff.
 */
public class AppLock {

    private static final String TAG = "AppLock";
    private static final String PREFS = "schooltracker_applock";
    private static final int ITERATIONS = 60000;
    private static final int KEY_LEN_BITS = 256;
    private static final int MAX_ATTEMPTS = 5;
    private static final long LOCKOUT_MS = 30000L;

    private static SharedPreferences prefs(Context ctx) {
        return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    private static String b64(byte[] b) {
        return Base64.encodeToString(b, Base64.NO_WRAP);
    }

    private static byte[] unb64(String s) {
        if (s == null || s.isEmpty()) return new byte[0];
        return Base64.decode(s, Base64.NO_WRAP);
    }

    private static String hash(String secret, byte[] salt) {
        try {
            KeySpec spec = new PBEKeySpec(secret.toCharArray(), salt, ITERATIONS, KEY_LEN_BITS);
            SecretKeyFactory f = SecretKeyFactory.getInstance("PBKDF2WithHmacSHA1");
            return b64(f.generateSecret(spec).getEncoded());
        } catch (Exception e) {
            Log.e(TAG, "hash fallo: " + e);
            return "";
        }
    }

    private static long now() {
        return System.currentTimeMillis();
    }

    public static String status(Context ctx) {
        SharedPreferences p = prefs(ctx);
        boolean enabled = p.getBoolean("enabled", false);
        String type = p.getString("type", "");
        long until = p.getLong("lockout_until", 0);
        long remaining = Math.max(0, until - now());
        int attempts = p.getInt("attempts", 0);
        int left = Math.max(0, MAX_ATTEMPTS - attempts);
        try {
            JSONObject o = new JSONObject();
            o.put("enabled", enabled);
            o.put("type", enabled ? type : "");
            o.put("lockoutSeconds", remaining / 1000);
            o.put("attemptsLeft", enabled ? left : MAX_ATTEMPTS);
            return o.toString();
        } catch (Exception e) {
            return "{\"enabled\":false,\"type\":\"\",\"lockoutSeconds\":0,\"attemptsLeft\":5}";
        }
    }

    public static String setEnabled(Context ctx, String type, String secret, String current, String recovery) {
        SharedPreferences p = prefs(ctx);
        boolean enabled = p.getBoolean("enabled", false);
        if (enabled) {
            // Hay que validar el código actual antes de cambiarlo.
            String curHash = p.getString("hash", "");
            byte[] salt = unb64(p.getString("salt", ""));
            if (curHash.isEmpty() || !curHash.equals(hash(current, salt))) {
                return "{\"ok\":false,\"error\":\"codigo actual incorrecto\"}";
            }
        }
        if (type == null || (!type.equals("pin") && !type.equals("pattern"))) {
            return "{\"ok\":false,\"error\":\"tipo inválido\"}";
        }
        if (secret == null || secret.length() < 4) {
            return "{\"ok\":false,\"error\":\"código demasiado corto\"}";
        }
        byte[] salt = new byte[16];
        new SecureRandom().nextBytes(salt);
        String h = hash(secret, salt);
        if (h.isEmpty()) {
            return "{\"ok\":false,\"error\":\"no se pudo generar el hash\"}";
        }
        android.content.SharedPreferences.Editor ed = p.edit()
            .putBoolean("enabled", true)
            .putString("type", type)
            .putString("salt", b64(salt))
            .putString("hash", h)
            .putInt("attempts", 0)
            .putLong("lockout_until", 0);
        if (recovery != null && !recovery.trim().isEmpty()) {
            byte[] rsalt = new byte[16];
            new SecureRandom().nextBytes(rsalt);
            ed.putString("recovery_salt", b64(rsalt));
            ed.putString("recovery_hash", hash(recovery.trim().toLowerCase(), rsalt));
        }
        ed.apply();
        return "{\"ok\":true}";
    }

    public static String verify(Context ctx, String secret) {
        SharedPreferences p = prefs(ctx);
        if (!p.getBoolean("enabled", false)) {
            return "{\"ok\":true,\"attemptsLeft\":5,\"lockoutSeconds\":0}";
        }
        long until = p.getLong("lockout_until", 0);
        long now = now();
        if (until > now) {
            return "{\"ok\":false,\"locked\":true,\"attemptsLeft\":0,\"lockoutSeconds\":" + ((until - now) / 1000) + "}";
        }
        String h = p.getString("hash", "");
        byte[] salt = unb64(p.getString("salt", ""));
        boolean ok = !h.isEmpty() && h.equals(hash(secret, salt));
        if (ok) {
            p.edit().putInt("attempts", 0).putLong("lockout_until", 0).apply();
            return "{\"ok\":true,\"attemptsLeft\":5,\"lockoutSeconds\":0}";
        }
        int attempts = p.getInt("attempts", 0) + 1;
        long newUntil = 0;
        if (attempts >= MAX_ATTEMPTS) {
            newUntil = now + LOCKOUT_MS;
            attempts = MAX_ATTEMPTS;
        }
        p.edit().putInt("attempts", attempts).putLong("lockout_until", newUntil).apply();
        int left = Math.max(0, MAX_ATTEMPTS - attempts);
        long lockSec = newUntil > 0 ? (newUntil - now) / 1000 : 0;
        return "{\"ok\":false,\"attemptsLeft\":" + left + ",\"lockoutSeconds\":" + lockSec + "}";
    }

    public static String disable(Context ctx, String current) {
        SharedPreferences p = prefs(ctx);
        if (!p.getBoolean("enabled", false)) {
            return "{\"ok\":true}";
        }
        String h = p.getString("hash", "");
        byte[] salt = unb64(p.getString("salt", ""));
        if (h.isEmpty() || !h.equals(hash(current, salt))) {
            return "{\"ok\":false,\"error\":\"codigo actual incorrecto\"}";
        }
        p.edit().clear().apply();
        return "{\"ok\":true}";
    }

    public static String resetWithRecovery(Context ctx, String recovery, String type, String secret) {
        SharedPreferences p = prefs(ctx);
        String rhash = p.getString("recovery_hash", "");
        byte[] rsalt = unb64(p.getString("recovery_salt", ""));
        if (rhash.isEmpty() || !rhash.equals(hash(recovery == null ? "" : recovery.trim().toLowerCase(), rsalt))) {
            return "{\"ok\":false,\"error\":\"palabra de recuperación incorrecta\"}";
        }
        // Reutiliza setEnabled validando con el código actual (que no tenemos);
        // por eso se hace directo aquí.
        if (type == null || (!type.equals("pin") && !type.equals("pattern"))) {
            return "{\"ok\":false,\"error\":\"tipo inválido\"}";
        }
        if (secret == null || secret.length() < 4) {
            return "{\"ok\":false,\"error\":\"código demasiado corto\"}";
        }
        byte[] salt = new byte[16];
        new SecureRandom().nextBytes(salt);
        String h = hash(secret, salt);
        if (h.isEmpty()) {
            return "{\"ok\":false,\"error\":\"no se pudo generar el hash\"}";
        }
        p.edit()
            .putBoolean("enabled", true)
            .putString("type", type)
            .putString("salt", b64(salt))
            .putString("hash", h)
            .putInt("attempts", 0)
            .putLong("lockout_until", 0)
            .apply();
        return "{\"ok\":true}";
    }
}
