package com.wails.app;

import android.app.Activity;
import android.content.Intent;
import android.print.PrintAttributes;
import android.print.PrintManager;
import android.util.Log;
import android.webkit.WebView;
import android.webkit.WebViewClient;

import androidx.core.content.FileProvider;

import java.io.File;

/**
 * Compartir e imprimir archivos.
 *
 * Port de `sharePdf` / `shareFile` / `printPdf` de `MainActivity.kt`
 * (proyecto Tauri original).
 *
 * El `content://` lo genera el FileProvider, declarado en el manifest con la
 * authority "${applicationId}.fileprovider" y las rutas de `res/xml/file_paths.xml`.
 */
public final class ShareFile {

    private static final String TAG = "ShareFile";

    private ShareFile() {
    }

    /** Comparte (o abre) un archivo con el MIME indicado. */
    public static void share(final Activity activity, final String path, final String mime) {
        if (activity == null) {
            Log.e(TAG, "share: sin Activity");
            return;
        }
        activity.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                try {
                    File file = new File(path);
                    if (!file.exists()) {
                        Log.e(TAG, "File not found: " + path);
                        return;
                    }
                    android.net.Uri uri = FileProvider.getUriForFile(
                            activity, activity.getPackageName() + ".fileprovider", file);
                    Intent shareIntent = new Intent(Intent.ACTION_SEND);
                    shareIntent.setType(mime == null || mime.isEmpty()
                            ? "application/octet-stream" : mime);
                    shareIntent.putExtra(Intent.EXTRA_STREAM, uri);
                    shareIntent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                    activity.startActivity(
                            Intent.createChooser(shareIntent, "Compartir archivo"));
                } catch (Exception e) {
                    Log.e(TAG, "Error sharing file: " + e.getMessage());
                }
            }
        });
    }

    /** Imprime un PDF (o cualquier documento que el WebView pueda renderizar). */
    public static void print(final Activity activity, final String path) {
        if (activity == null) {
            Log.e(TAG, "print: sin Activity");
            return;
        }
        activity.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                try {
                    final File file = new File(path);
                    if (!file.exists()) {
                        Log.e(TAG, "Source file not found: " + path);
                        return;
                    }
                    WebView webView = new WebView(activity);
                    webView.setWebViewClient(new WebViewClient() {
                        @Override
                        public boolean shouldOverrideUrlLoading(WebView view, String url) {
                            return false;
                        }

                        @Override
                        public void onPageFinished(WebView view, String url) {
                            try {
                                PrintManager printManager = (PrintManager)
                                        activity.getSystemService(Activity.PRINT_SERVICE);
                                PrintAttributes printAttributes = new PrintAttributes.Builder()
                                        .setMediaSize(PrintAttributes.MediaSize.NA_LETTER)
                                        .setResolution(new PrintAttributes.Resolution(
                                                "pdf", "pdf", 300, 300))
                                        .setMinMargins(PrintAttributes.Margins.NO_MARGINS)
                                        .build();
                                printManager.print(
                                        "PDF_" + System.currentTimeMillis(),
                                        webView.createPrintDocumentAdapter(
                                                "PDF_" + System.currentTimeMillis()),
                                        printAttributes);
                            } catch (Exception e) {
                                Log.e(TAG, "Error printing PDF: " + e.getMessage());
                            }
                        }
                    });
                    webView.loadUrl("file://" + file.getAbsolutePath());
                } catch (Exception e) {
                    Log.e(TAG, "Error printing PDF: " + e.getMessage());
                }
            }
        });
    }
}
