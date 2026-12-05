package com.wails.app;

import android.net.Uri;
import android.util.Log;

import androidx.activity.ComponentActivity;
import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.contract.ActivityResultContracts;
import androidx.core.content.FileProvider;

import com.google.mlkit.vision.common.InputImage;
import com.google.mlkit.vision.text.Text;
import com.google.mlkit.vision.text.TextRecognition;
import com.google.mlkit.vision.text.TextRecognizer;
import com.google.mlkit.vision.text.latin.TextRecognizerOptions;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;

/**
 * Camera + on-device OCR for importing a student list written on paper.
 *
 * The teacher photographs the list; ML Kit extracts the text and this class
 * emits one JSON event with the detected lines. The UI shows them in an
 * editable review modal (where year/school/grade/section are chosen) and then
 * imports through the normal add_student path.
 *
 * The camera result is asynchronous, so {@link #start()} only launches it; the
 * real payload arrives later as the "students:scan" event:
 *
 *   {ok:true, lines:["Juan Pérez", ...], text:"<full text>"}
 *   {ok:false, cancelled:true}              (user backed out)
 *   {ok:false, error:"..."}                 (permission / OCR / capture)
 */
final class StudentScanner {
    private static final String TAG = "StudentScanner";
    private static final String EVENT = "students:scan";

    private static ComponentActivity activity;
    private static ActivityResultLauncher<Uri> launcher;
    private static File pendingFile;
    private static volatile boolean busy;

    private StudentScanner() {
    }

    /** Registers the launcher. Must be called from onCreate (SchoolTracker.init). */
    static synchronized void init(ComponentActivity act) {
        if (launcher != null) {
            return;
        }
        activity = act;
        launcher = act.registerForActivityResult(
                new ActivityResultContracts.TakePicture(),
                success -> onResult(success));
    }

    /**
     * Launches the camera. Returns a short status string for the JNI envelope;
     * errors are also delivered through the "students:scan" event because the
     * result itself is asynchronous.
     */
    static synchronized String start() {
        final ComponentActivity act = activity;
        if (act == null || launcher == null) {
            emit(errorJson("scanner unavailable"));
            return "unavailable";
        }
        if (busy) {
            return "busy";
        }
        try {
            File dir = new File(act.getCacheDir(), "captures");
            if (!dir.exists()) {
                dir.mkdirs();
            }
            pendingFile = new File(dir, "scan_" + System.currentTimeMillis() + ".jpg");
            Uri uri = FileProvider.getUriForFile(
                    act, act.getPackageName() + ".fileprovider", pendingFile);
            busy = true;
            act.runOnUiThread(() -> {
                try {
                    launcher.launch(uri);
                } catch (Exception e) {
                    busy = false;
                    emit(errorJson("capture failed: " + e.getMessage()));
                }
            });
            return "started";
        } catch (Exception e) {
            busy = false;
            emit(errorJson("capture failed: " + e.getMessage()));
            return "error";
        }
    }

    private static void onResult(boolean success) {
        File file = pendingFile;
        pendingFile = null;
        if (!success) {
            busy = false;
            emit(cancelledJson());
            return;
        }
        if (file == null || !file.exists() || file.length() == 0) {
            busy = false;
            emit(errorJson("empty capture"));
            return;
        }
        recognize(file);
    }

    private static void recognize(File file) {
        final ComponentActivity act = activity;
        if (act == null) {
            busy = false;
            emit(errorJson("scanner unavailable"));
            return;
        }
        final TextRecognizer recognizer =
                TextRecognition.getClient(TextRecognizerOptions.DEFAULT_OPTIONS);
        try {
            InputImage image = InputImage.fromFilePath(act, Uri.fromFile(file));
            recognizer.process(image)
                    .addOnSuccessListener(result -> {
                        busy = false;
                        emit(resultJson(result));
                        closeQuietly(recognizer);
                        safeDelete(file);
                    })
                    .addOnFailureListener(e -> {
                        busy = false;
                        emit(errorJson("ocr failed: " + e.getMessage()));
                        closeQuietly(recognizer);
                        safeDelete(file);
                    });
        } catch (Exception e) {
            busy = false;
            emit(errorJson("ocr failed: " + e.getMessage()));
            closeQuietly(recognizer);
            safeDelete(file);
        }
    }

    private static String resultJson(Text result) {
        try {
            JSONArray lines = new JSONArray();
            for (Text.TextBlock block : result.getTextBlocks()) {
                for (Text.Line line : block.getLines()) {
                    String text = line.getText() == null ? "" : line.getText().trim();
                    if (isCandidateName(text)) {
                        lines.put(text);
                    }
                }
            }
            JSONObject o = new JSONObject();
            o.put("ok", true);
            o.put("lines", lines);
            o.put("text", result.getText() == null ? "" : result.getText());
            return o.toString();
        } catch (Exception e) {
            return errorJson("ocr parse failed");
        }
    }

    /**
     * Keeps plausible name lines: at least 3 characters, at least one letter,
     * and not a pure number/date. The review modal lets the teacher fix the
     * rest, so this only drops obvious noise (empty lines, list numbers,
     * dates). Headers are left in on purpose: the teacher can delete them.
     */
    private static boolean isCandidateName(String s) {
        if (s == null) {
            return false;
        }
        String t = s.trim();
        if (t.length() < 3) {
            return false;
        }
        boolean hasLetter = false;
        for (int i = 0; i < t.length(); i++) {
            if (Character.isLetter(t.charAt(i))) {
                hasLetter = true;
                break;
            }
        }
        if (!hasLetter) {
            return false;
        }
        // Drop lines that are only a list number ("1", "2.", "#3").
        String stripped = t.replaceAll("[0-9.#\\-–—) ]", "");
        return stripped.length() > 0;
    }

    private static void emit(String json) {
        try {
            SchoolTracker.emitToJs(activity, EVENT, json);
        } catch (Throwable t) {
            Log.w(TAG, "No se pudo emitir " + EVENT, t);
        }
    }

    private static String errorJson(String msg) {
        try {
            return new JSONObject()
                    .put("ok", false)
                    .put("error", msg == null ? "error" : msg)
                    .toString();
        } catch (Exception e) {
            return "{\"ok\":false,\"error\":\"error\"}";
        }
    }

    private static String cancelledJson() {
        try {
            return new JSONObject().put("ok", false).put("cancelled", true).toString();
        } catch (Exception e) {
            return "{\"ok\":false,\"cancelled\":true}";
        }
    }

    private static void closeQuietly(TextRecognizer recognizer) {
        try {
            if (recognizer != null) {
                recognizer.close();
            }
        } catch (Exception ignored) {
        }
    }

    private static void safeDelete(File f) {
        try {
            if (f != null && f.exists()) {
                f.delete();
            }
        } catch (Exception ignored) {
        }
    }
}
