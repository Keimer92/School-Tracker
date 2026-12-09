package com.wails.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.Context;
import android.content.SharedPreferences;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.util.Log;

import androidx.core.app.NotificationCompat;
import androidx.work.Constraints;
import androidx.work.ExistingWorkPolicy;
import androidx.work.ExistingPeriodicWorkPolicy;
import androidx.work.ForegroundInfo;
import androidx.work.NetworkType;
import androidx.work.OneTimeWorkRequest;
import androidx.work.PeriodicWorkRequest;
import androidx.work.WorkManager;
import androidx.work.Worker;
import androidx.work.WorkerParameters;

import java.util.concurrent.TimeUnit;

public class SyncOnConnectWorker extends Worker {
    private static final String TAG = "SyncOnConnectWorker";
    private static final String UNIQUE_WORK = "d1_background_sync";
    private static final String CONNECTIVITY_WORK = "d1_sync_on_connect";
    private static final String PREFS = "schooltracker_d1_background_sync";
    private static final String KEY_ENABLED = "enabled";
    private static final String KEY_APPLIED_CHANGES = "applied_changes";
    private static final String CHANNEL_ID = "d1_background_sync";
    private static final int NOTIFICATION_ID = 0xD1;
    private static final long SYNC_INTERVAL_MINUTES = 15;

    static {
        System.loadLibrary("wails");
    }

    private static native int nativeSyncD1(String filesDir);

    public SyncOnConnectWorker(Context context, WorkerParameters params) {
        super(context, params);
    }

    @Override
    public Result doWork() {
        Context context = getApplicationContext();
        if (!isEnabled(context) || MainActivity.isAppInForeground()) {
            return Result.success();
        }
        try {
            setForegroundAsync(foregroundInfo(context)).get();
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            return Result.retry();
        } catch (Exception e) {
            Log.e(TAG, "Could not start foreground sync", e);
            return Result.retry();
        }

        final int result;
        try {
            result = nativeSyncD1(context.getFilesDir().getAbsolutePath());
        } catch (UnsatisfiedLinkError | RuntimeException e) {
            Log.e(TAG, "Background D1 sync could not run", e);
            return Result.retry();
        }

        if (result == 0) {
            Log.w(TAG, "Background D1 sync failed; WorkManager will retry");
            return Result.retry();
        }
        if (result == 3) {
            configure(context, false);
            return Result.success();
        }
        if (result == 2) {
            preferences(context).edit().putBoolean(KEY_APPLIED_CHANGES, true).commit();
        }
        return Result.success();
    }

    public static void configure(Context context, boolean enabled) {
        preferences(context).edit().putBoolean(KEY_ENABLED, enabled).commit();
        if (enabled) {
            schedule(context);
        } else {
            WorkManager.getInstance(context).cancelUniqueWork(UNIQUE_WORK);
            WorkManager.getInstance(context).cancelUniqueWork(CONNECTIVITY_WORK);
        }
    }

    public static void scheduleImmediate(Context context) {
        if (!isEnabled(context)) return;
        Constraints constraints = networkConstraints();
        OneTimeWorkRequest request = new OneTimeWorkRequest.Builder(SyncOnConnectWorker.class)
                .setConstraints(constraints)
                .build();
        WorkManager.getInstance(context).enqueueUniqueWork(
                CONNECTIVITY_WORK, ExistingWorkPolicy.KEEP, request);
    }

    public static boolean takeAppliedChanges(Context context) {
        SharedPreferences prefs = preferences(context);
        boolean changed = prefs.getBoolean(KEY_APPLIED_CHANGES, false);
        if (changed) {
            prefs.edit().putBoolean(KEY_APPLIED_CHANGES, false).commit();
        }
        return changed;
    }

    private static SharedPreferences preferences(Context context) {
        return context.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    private static boolean isEnabled(Context context) {
        return preferences(context).getBoolean(KEY_ENABLED, false);
    }

    private static PeriodicWorkRequest request() {
        return new PeriodicWorkRequest.Builder(
                SyncOnConnectWorker.class, SYNC_INTERVAL_MINUTES, TimeUnit.MINUTES)
                .setConstraints(networkConstraints())
                .build();
    }

    private static Constraints networkConstraints() {
        return new Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build();
    }

    private static void schedule(Context context) {
        WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                UNIQUE_WORK, ExistingPeriodicWorkPolicy.KEEP, request());
    }

    private static ForegroundInfo foregroundInfo(Context context) {
        NotificationManager manager = (NotificationManager)
                context.getSystemService(Context.NOTIFICATION_SERVICE);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            manager.createNotificationChannel(new NotificationChannel(
                    CHANNEL_ID, "Cloud sync", NotificationManager.IMPORTANCE_LOW));
        }
        Notification notification = new NotificationCompat.Builder(context, CHANNEL_ID)
                .setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentTitle("School Tracker")
                .setContentText("Syncing with Cloudflare")
                .setCategory(NotificationCompat.CATEGORY_PROGRESS)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .build();
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            return new ForegroundInfo(NOTIFICATION_ID, notification,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
        }
        return new ForegroundInfo(NOTIFICATION_ID, notification);
    }
}
