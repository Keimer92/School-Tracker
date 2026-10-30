package com.wails.app;

import android.app.Activity;
import android.content.Intent;
import android.util.Log;

import androidx.activity.ComponentActivity;
import androidx.activity.result.ActivityResultCallback;
import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.contract.ActivityResultContracts;

import com.google.android.gms.auth.GoogleAuthUtil;
import com.google.android.gms.auth.api.signin.GoogleSignIn;
import com.google.android.gms.auth.api.signin.GoogleSignInAccount;
import com.google.android.gms.auth.api.signin.GoogleSignInOptions;
import com.google.android.gms.common.api.ApiException;
import com.google.android.gms.common.api.Scope;
import com.google.android.gms.tasks.Task;

import org.json.JSONObject;

import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * Sign-In nativo de Google + credencial de dispositivo para Google Drive.
 *
 * Port de la parte de Google de `MainActivity.kt` (proyecto Tauri original):
 * `startGoogleSignIn`, `handleGoogleSignInResult`, `requestDriveToken` y
 * `takeLastGoogleAuthResult`.
 *
 * El resultado NO se devuelve por el return de la llamada: el selector de
 * cuenta es asincrono, asi que el resultado queda guardado y el frontend (o Go)
 * lo pide despues con `takeLastGoogleResult`.
 */
public final class GoogleSignInHelper {

    private static final String TAG = "GoogleNativeAuth";

    /**
     * El prefijo `oauth2:` NO es decorativo. `GoogleAuthUtil.getToken` lo exige
     * para pedir un access token de OAuth2. Sin el prefijo el scope viaja como
     * un `service` heredado y la peticion NO es de OAuth2.
     */
    private static final String DRIVE_SCOPE = "oauth2:https://www.googleapis.com/auth/drive.appdata";
    private static final String DRIVE_APPDATA_SCOPE = "https://www.googleapis.com/auth/drive.appdata";
    private static final String DRIVE_FILE_SCOPE = "https://www.googleapis.com/auth/drive.file";

    private static final ExecutorService EXECUTOR = Executors.newSingleThreadExecutor();

    private static ComponentActivity activity;
    private static ActivityResultLauncher<Intent> launcher;

    private static volatile String lastAuthResult;
    private static volatile String lastDriveTokenResult;

    private GoogleSignInHelper() {
    }

    /** Registra el launcher. Debe llamarse desde `onCreate`. */
    public static synchronized void init(ComponentActivity act) {
        if (launcher != null) {
            return;
        }
        activity = act;
        launcher = act.registerForActivityResult(
                new ActivityResultContracts.StartActivityForResult(),
                new ActivityResultCallback<
                        androidx.activity.result.ActivityResult>() {
                    @Override
                    public void onActivityResult(
                            androidx.activity.result.ActivityResult result) {
                        handleSignInResult(result == null ? null : result.getData());
                    }
                });
    }

    /**
     * Lanza el selector nativo de cuenta de Google.
     * No se hace `signOut()` antes: es asincrono y puede borrar la cuenta
     * recien seleccionada tras el resultado del picker, haciendo que
     * `getLastSignedInAccount()` retorne null en `requestDriveToken`.
     */
    public static void startGoogleSignIn(String serverClientId) {
        final ComponentActivity act = activity;
        if (act == null || launcher == null) {
            emitAuthError(act, "Google Sign-In no esta inicializado");
            return;
        }
        try {
            Log.i(TAG, "Iniciando sign-in nativo");
            lastAuthResult = null;
            GoogleSignInOptions gso = new GoogleSignInOptions.Builder(
                    GoogleSignInOptions.DEFAULT_SIGN_IN)
                    .requestEmail()
                    .requestScopes(new Scope(DRIVE_FILE_SCOPE), new Scope(DRIVE_APPDATA_SCOPE))
                    .requestServerAuthCode(serverClientId)
                    .requestIdToken(serverClientId)
                    .build();
            final com.google.android.gms.auth.api.signin.GoogleSignInClient client =
                    GoogleSignIn.getClient(act, gso);
            final Intent intent = client.getSignInIntent();
            act.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    try {
                        launcher.launch(intent);
                    } catch (Exception e) {
                        Log.e(TAG, "Error lanzando sign-in: " + e.getMessage());
                        emitAuthError(activity, e.getMessage());
                    }
                }
            });
        } catch (Exception e) {
            Log.e(TAG, "Error lanzando sign-in: " + e.getMessage());
            emitAuthError(act, e.getMessage());
        }
    }

    private static void handleSignInResult(Intent data) {
        Activity act = activity;
        try {
            Task<GoogleSignInAccount> task = GoogleSignIn.getSignedInAccountFromIntent(data);
            GoogleSignInAccount account = task.getResult(ApiException.class);
            Log.i(TAG, "Sign-in OK, email=" + (account.getEmail() == null ? "?" : account.getEmail()));
            JSONObject json = new JSONObject();
            json.put("ok", true);
            json.put("serverAuthCode", account.getServerAuthCode() == null
                    ? "" : account.getServerAuthCode());
            json.put("idToken", account.getIdToken() == null ? "" : account.getIdToken());
            json.put("email", account.getEmail() == null ? "" : account.getEmail());
            json.put("displayName", account.getDisplayName() == null ? "" : account.getDisplayName());
            if (account.getPhotoUrl() != null) {
                json.put("photoUrl", account.getPhotoUrl().toString());
            }
            emitAuthResult(json.toString());
        } catch (Exception e) {
            int statusCode = -1;
            if (e instanceof ApiException) {
                statusCode = ((ApiException) e).getStatusCode();
            }
            boolean cancelled = statusCode == 12501;
            Log.e(TAG, "Sign-in error: status=" + statusCode + " msg=" + e.getMessage());
            JSONObject json = new JSONObject();
            try {
                json.put("ok", false);
                json.put("cancelled", cancelled);
                json.put("statusCode", statusCode);
                json.put("error", e.getMessage() == null
                        ? "error desconocido" : e.getMessage().replace("\"", "'"));
            } catch (Exception ignored) {
            }
            emitAuthResult(json.toString());
        }
    }

    /**
     * Autorizacion NATIVA de Drive (credencial de dispositivo).
     *
     * `GoogleAuthUtil.getToken` pide una credencial de DISPOSITIVO, que Google
     * Play Services autoriza a nivel de sistema y reemite solo cuando vence.
     * `getToken` ES BLOQUEANTE (hace red), asi que corre en un executor.
     */
    public static void requestDriveToken() {
        final ComponentActivity act = activity;
        if (act == null) {
            return;
        }
        // Sin cuenta de Google en el dispositivo no hay credencial que emitir:
        // hay que pasar antes por el selector nativo.
        GoogleSignInAccount account = GoogleSignIn.getLastSignedInAccount(act);
        if (account == null) {
            emitDriveTokenResult("{\"ok\":false,\"error\":\"sin cuenta de Google en el dispositivo\"}");
            return;
        }
        EXECUTOR.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    // `getToken` NO acepta `GoogleSignInAccount`: pide un
                    // `android.accounts.Account`. Para una cuenta Google el tipo
                    // de cuenta es "com.google".
                    android.accounts.Account gmsAccount = new android.accounts.Account(
                            account.getEmail() == null ? "" : account.getEmail(), "com.google");
                    String token = GoogleAuthUtil.getToken(act, gmsAccount, DRIVE_SCOPE);
                    // Las credenciales de dispositivo duran ~1 hora. Se acota a
                    // 55 minutos para que el margen de refresco del frontend caiga
                    // siempre aca y renueve antes de que Google la venza.
                    JSONObject json = new JSONObject();
                    json.put("ok", true);
                    json.put("accessToken", token);
                    json.put("expiresInSec", 3300);
                    emitDriveTokenResult(json.toString());
                } catch (Exception e) {
                    Log.e(TAG, "getToken fallo: " + e.getMessage());
                    try {
                        JSONObject json = new JSONObject();
                        json.put("ok", false);
                        json.put("error", e.getMessage() == null
                                ? "sin token de Drive" : e.getMessage().replace("\"", "'"));
                        emitDriveTokenResult(json.toString());
                    } catch (Exception ignored) {
                    }
                }
            }
        });
    }

    /** Ultimo resultado del sign-in (o "{}" si todavia no hay). */
    public static String takeLastAuthResult() {
        String value = lastAuthResult;
        lastAuthResult = null;
        return value == null ? "{}" : value;
    }

    /** Ultimo resultado del pedido de token de Drive (o "{}" si todavia no hay). */
    public static String takeLastDriveTokenResult() {
        String value = lastDriveTokenResult;
        lastDriveTokenResult = null;
        return value == null ? "{}" : value;
    }

    /**
     * Ultimo resultado de Google disponible: primero el del sign-in y, si no
     * hay, el del token de Drive.
     */
    public static String takeLastResult() {
        String auth = lastAuthResult;
        if (auth != null) {
            lastAuthResult = null;
            return auth;
        }
        String drive = lastDriveTokenResult;
        if (drive != null) {
            lastDriveTokenResult = null;
            return drive;
        }
        return "{}";
    }

    private static void emitAuthResult(String json) {
        lastAuthResult = json;
        ComponentActivity act = activity;
        SchoolTracker.emitToJs(act, "google-native-auth-result", json);
    }

    private static void emitAuthError(ComponentActivity act, String message) {
        String msg = message == null ? "error" : message.replace("\"", "'");
        emitAuthResult("{\"ok\":false,\"error\":\"" + msg + "\"}");
    }

    private static void emitDriveTokenResult(String json) {
        lastDriveTokenResult = json;
        ComponentActivity act = activity;
        SchoolTracker.emitToJs(act, "drive-token-result", json);
    }
}
