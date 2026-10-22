# Copia de seguridad de los assets de Android

Esta carpeta es una **copia** de los archivos de `build/android/` que el
template de Wails **sobreescribe** cuando se corre:

```bash
wails3 task common:update:build-assets
```

Ese comando extrae los assets del template (`gosod.Extract` no pregunta nada) y
deja en su versión original: el `MainActivity.java`, el `AndroidManifest.xml`,
el `strings.xml`, el `file_paths.xml`, el `build.gradle` y los iconos.

En este proyecto, esos archivos están **personalizados** y se perderían:

| Archivo | Qué se perdería |
|---|---|
| `app/src/main/java/com/wails/app/MainActivity.java` | el deep link (`schooltracker://`), el botón "atrás" y el re-armado de la alarma del respaldo |
| `app/src/main/AndroidManifest.xml` | el `intent-filter` del deep link y los receivers (asistencia, respaldo) |
| `app/src/main/res/values/strings.xml` | el nombre de la app ("School Tracker") |
| `app/src/main/res/mipmap-*/ic_launcher*.png` | el icono de la app |
| `app/build.gradle`, `app/src/main/res/xml/file_paths.xml` | permisos, `applicationId` y el FileProvider |

## Cómo se usa

```bash
# 1. Tras editar cualquiera de esos archivos, actualizar la copia:
wails3 task android:snapshot-assets

# 2. Si se corrio `update:build-assets`, restaurar:
wails3 task android:restore-assets

# 3. Para ver si la copia esta al dia:
wails3 task android:check-assets
```

## Lo que NO se guarda aqui

`build/android/Taskfile.yml` queda fuera a propósito: se edita seguido y una
copia vieja podría revertir un cambio sin avisar. Si el `update:build-assets` lo
pisa, se recupera con git:

```bash
git checkout build/android/Taskfile.yml
```
