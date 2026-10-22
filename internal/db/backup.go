package db

// Respaldo local al cerrar la app.
//
// Equivale al `CloseRequested` del proyecto Tauri (Rust), que copiaba la base
// a `School Tracker/Backups` rotando `MAX_BACKUPS_LOCALES` ANTES de cerrar.
//
// Va en Go (y no en el frontend) por el mismo motivo que en el original: al
// cerrar, el WebView ya puede estar empezando a desmontarse y un `invoke` en
// vuelo puede no resolver nunca, dejando el backup sin hacer. Acá no depende
// del WebView.
//
// Solo tiene sentido en escritorio: en Android el respaldo lo hace la alarma
// nativa (`LocalBackupScheduler`), que ademas corre con la app CERRADA.

import "log"

// BackupOnClose hace un respaldo local rotado.
//
// Es segura de llamar aunque la base no este abierta (instalacion nueva, app
// sin inicializar): en ese caso no hace nada.
func BackupOnClose() {
	conn, err := Default()
	if err != nil || conn == nil {
		// Sin base abierta no hay nada que respaldar (instalacion nueva).
		return
	}
	// Un panic a mitad del cierre dejaria la app colgada: se traga.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Backup] panic en el respaldo de cierre: %v", r)
		}
	}()

	ruta, err := RunLocalBackup(conn, MAX_BACKUPS_LOCALES)
	if err != nil {
		log.Printf("[Backup] fallo el respaldo de cierre: %v", err)
		return
	}
	log.Printf("[Backup] respaldo de cierre: %s", ruta)
}
