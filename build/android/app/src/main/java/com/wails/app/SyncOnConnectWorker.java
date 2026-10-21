package com.wails.app;

import android.content.Context;
import android.content.Intent;
import android.util.Log;

import androidx.work.OneTimeWorkRequest;
import androidx.work.WorkManager;
import androidx.work.Worker;
import androidx.work.WorkerParameters;

import java.util.concurrent.TimeUnit;

/**
 * Sync al recuperar conexion.
 *
 * Port de `SyncOnConnectWorker.kt` (proyecto Tauri original).
 *
 * Queda PREPARADO: el sync con D1 todavia no existe en el port a Go, asi que
 * el worker solo avisa (abre la app con la accion SYNC_ON_CONNECT) para que el
 * frontend pueda reaccionar cuando el sync este disponible.
 */
public class SyncOnConnectWorker extends Worker {

    public static final String ACTION_SYNC_ON_CONNECT = "com.wails.app.SYNC_ON_CONNECT";
    private static final String TAG = "SyncOnConnectWorker";
    private static final String TAG_WORK = "sync_on_connect";

    public SyncOnConnectWorker(Context appContext, WorkerParameters workerParams) {
        super(appContext, workerParams);
    }

    @Override
    public Result doWork() {
        Log.i(TAG, "Ejecutando sync por reconexion");
        try {
            Intent intent = new Intent(ACTION_SYNC_ON_CONNECT);
            intent.setPackage(getApplicationContext().getPackageName());
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            getApplicationContext().startActivity(intent);
            Log.i(TAG, "Evento de sync disparado");
            return Result.success();
        } catch (Exception e) {
            Log.e(TAG, "Error: " + e.getMessage());
            return Result.failure();
        }
    }

    public static void schedule(Context context, long delaySeconds) {
        try {
            OneTimeWorkRequest request = new OneTimeWorkRequest.Builder(SyncOnConnectWorker.class)
                    .setInitialDelay(delaySeconds, TimeUnit.SECONDS)
                    .addTag(TAG_WORK)
                    .build();
            WorkManager.getInstance(context).enqueue(request);
            Log.i(TAG, "Programado con delay=" + delaySeconds + "s");
        } catch (Exception e) {
            Log.w(TAG, "No se pudo programar el sync: " + e.getMessage());
        }
    }

    public static void cancel(Context context) {
        try {
            WorkManager.getInstance(context).cancelAllWorkByTag(TAG_WORK);
        } catch (Exception e) {
            Log.w(TAG, "No se pudo cancelar el sync: " + e.getMessage());
        }
    }
}
