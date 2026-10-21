//go:build android && devserver

package main

import (
	"log"
	"os"
)

// devServerURL es el Vite de desarrollo. Se puede cambiar en el build con
// `-ldflags "-X main.devServerURL=http://localhost:OTRO"`; por defecto es el
// puerto que usa el Taskfile (`VITE_PORT`, 9245).
var devServerURL = "http://localhost:9245"

// Modo desarrollo en Android (HMR).
//
// Wails detecta que hay que servir el frontend desde Vite mirando la variable
// de entorno `FRONTEND_DEVSERVER_URL` (ver `internal/assetserver/build_dev.go`
// y `pkg/application/application_dev.go`). En Windows la pone `wails3 dev`,
// pero **en Android no se le pueden pasar variables de entorno al proceso de
// la app**: el `.so` arranca sin ellas y el asset server sirve los assets
// embebidos, que es lo que obliga a recompilar el APK en cada cambio.
//
// Este archivo (solo con `-tags devserver`, que pone la tarea
// `wails3 task android:dev`) fija la URL antes de que `application.New()`
// corra, para que el proxy del asset server apunte al Vite de la PC.
//
// El puerto lo publica en el teléfono `adb reverse tcp:9245 tcp:9245`: para la
// app es `localhost`, y adb lo reenvía al Vite de desarrollo.
//
// OJO: con esta build la app NO arranca si Vite no está corriendo (Wails
// reintenta ~5 s y aborta). Es un APK de desarrollo, no de uso diario.
func init() {
	if os.Getenv("FRONTEND_DEVSERVER_URL") != "" {
		return
	}
	if err := os.Setenv("FRONTEND_DEVSERVER_URL", devServerURL); err != nil {
		log.Printf("[dev] no se pudo fijar FRONTEND_DEVSERVER_URL: %v", err)
		return
	}
	log.Printf("[dev] frontend desde Vite: %s (recordá `adb reverse tcp:9245 tcp:9245`)", devServerURL)
}
