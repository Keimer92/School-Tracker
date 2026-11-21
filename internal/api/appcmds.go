package api

// Handlers de los comandos de NIVEL DE APLICACIÓN: plantillas de
// instrumentos, respaldo local, huella de la base, reinicios, reparación de
// integridad, exportación completa y primitivas de archivo.
//
// Los nombres de los comandos y de los argumentos son EXACTAMENTE los que el
// frontend ya usaba contra Tauri: no se tocan.
//
// La lógica (SQL, transacciones y tombstones) vive en `internal/db/appcmds.go`.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"runtime"

	native "schooltracker/internal/android"
	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Registro
// ---------------------------------------------------------------------------

// registerAppCmds registra los comandos de nivel de aplicación.
func registerAppCmds(s *Service) {
	// --- A. Plantillas de instrumentos --------------------------------------

	s.Register("get_instrumento_plantillas", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Propietario string `json:"propietario"`
			Alcance     string `json:"alcance"`
		}
		if len(args) > 0 {
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetInstrumentoPlantillas(conn, a.Propietario, a.Alcance == "catalogo")
	})

	s.Register("save_instrumento_plantilla", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Plantilla struct {
				ID          int64  `json:"id"`
				Propietario string `json:"propietario"`
				Nombre      string `json:"nombre"`
				Tipo        string `json:"tipo"`
				Definicion  string `json:"definicion"`
			} `json:"plantilla"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.SaveInstrumentoPlantilla(
			conn,
			a.Plantilla.ID,
			a.Plantilla.Nombre,
			a.Plantilla.Tipo,
			a.Plantilla.Definicion,
			a.Plantilla.Propietario,
		)
	})

	s.Register("delete_instrumento_plantilla", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID int64 `json:"id"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteInstrumentoPlantilla(conn, a.ID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// --- B. Respaldo local --------------------------------------------------

	s.Register("run_local_backup", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Keep int64 `json:"keep"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.RunLocalBackup(conn, int(a.Keep))
	})

	s.Register("set_local_backup_config", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Activo       bool  `json:"activo"`
			IntervaloMin int64 `json:"intervaloMin"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetLocalBackupConfig(conn, a.Activo, a.IntervaloMin); err != nil {
			return nil, err
		}
		// En Android el respaldo lo dispara la ALARMA del sistema (para que
		// corra con la app cerrada), asi que hay que avisarle a Java que
		// reprograme la alarma. En escritorio no hay alarma: ahi lo agenda el
		// frontend mientras la app esta abierta, y el puente nativo no existe.
		if runtime.GOOS == "android" {
			if err := native.ConfigureLocalBackup(a.Activo, int(a.IntervaloMin)); err != nil {
				log.Printf("[Backup] no se pudo configurar la alarma nativa: %v", err)
			}
		}
		return nil, nil
	})

	// --- C. Huella de la base -----------------------------------------------

	s.Register("leer_huella_base", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.LeerHuellaBase(conn)
	})

	s.Register("leer_huella_archivo", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Path string `json:"path"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return db.LeerHuellaArchivo(a.Path)
	})

	s.Register("escribir_huella_base", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Fecha  string `json:"fecha"`
			Origen string `json:"origen"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.EscribirHuellaBase(conn, a.Fecha, a.Origen); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("has_local_changes", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Since string `json:"since"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.HasLocalChanges(conn, a.Since)
	})

	// --- D. Reinicios --------------------------------------------------------

	s.Register("reset_local_database", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.ResetLocalDatabase(conn); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("reset_profile_account", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.ResetProfileAccount(conn); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("factory_reset", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.FactoryReset(conn); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("migrate_settings_from_localstorage", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.MigrateSettingsFromLocalStorage(conn)
	})

	// --- E. Reparación de integridad ----------------------------------------

	s.Register("reparar_integridad_notas", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.RepararIntegridadNotas(conn)
	})

	// --- F. Exportación completa ---------------------------------------------

	s.Register("get_all_local_data_json", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetAllLocalDataJSON(conn)
	})

	s.Register("get_all_local_data_since", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Since string `json:"since"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetAllLocalDataSince(conn, a.Since)
	})

	// --- G. Primitivas de archivo ---------------------------------------------

	s.Register("guardar_en_descargas", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Path    string `json:"path"`
			Mime    string `json:"mime"`
			Carpeta string `json:"carpeta"`
			Nombre  string `json:"nombre"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		// En Android no se puede escribir en "Descargas" con la API de
		// archivos (Android lo restringe: va por MediaStore), así que se usa
		// el puente JNI (`saveToDownloads`), que usa MediaStore y devuelve
		// la ruta final.
		if runtime.GOOS == "android" {
			return native.SaveToDownloads(a.Path, a.Mime, a.Carpeta, a.Nombre)
		}
		return db.GuardarEnDescargas(a.Path, a.Mime, a.Carpeta, a.Nombre)
	})

	s.Register("create_folder_and_save_file", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FolderPath string `json:"folderPath"`
			FilePath   string `json:"filePath"`
			// El contenido del archivo: base64 (como lo genera el
			// frontend con `btoa`) o un array de bytes (como el `Vec<u8>`
			// del original en Rust).
			FileData json.RawMessage `json:"fileData"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		datos, err := contenidoBinario(a.FileData)
		if err != nil {
			return nil, err
		}
		if err := db.CreateFolderAndSaveFile(a.FolderPath, a.FilePath, datos); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// contenidoBinario acepta el contenido del archivo como base64 (string) o como
// un array de bytes (números), que es lo que esperaba el `Vec<u8>` del
// original en Rust.
func contenidoBinario(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("falta el contenido del archivo")
	}
	var comoBytes []byte
	if err := json.Unmarshal(raw, &comoBytes); err == nil {
		return base64.StdEncoding.EncodeToString(comoBytes), nil
	}
	var comoTexto string
	if err := json.Unmarshal(raw, &comoTexto); err == nil {
		return comoTexto, nil
	}
	return "", fmt.Errorf("el contenido del archivo no es base64 ni un array de bytes")
}
