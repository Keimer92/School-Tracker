package drive

// Páginas HTML que se muestran en el navegador al terminar el login.
//
// El texto está en español (con "vos") porque es la convención del proyecto
// original, y el diseño es el "glass" oscuro que usaba el original.

// successHTML es la página de confirmación (el login funcionó).
func successHTML() string {
	return `<!DOCTYPE html><html lang="es"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Conectado a Google Drive</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;
background:#0f172a;font-family:system-ui,-apple-system,'SF Pro Text',sans-serif;overflow:hidden}
.bg{position:fixed;top:0;left:0;width:100%;height:100%;
background:radial-gradient(circle at 50% 50%,rgba(99,102,241,.15),transparent 70%);pointer-events:none}
.card{position:relative;background:rgba(30,41,59,.8);backdrop-filter:blur(20px);
border:1px solid rgba(255,255,255,.1);border-radius:24px;padding:3rem 2.5rem;text-align:center;
max-width:420px;width:90%;box-shadow:0 25px 50px -12px rgba(0,0,0,.5);animation:slideUp .6s ease-out}
@keyframes slideUp{from{opacity:0;transform:translateY(20px)}to{opacity:1;transform:translateY(0)}}
.check{width:80px;height:80px;margin:0 auto 1.5rem;background:linear-gradient(135deg,#10b981,#059669);
border-radius:50%;display:flex;align-items:center;justify-content:center;
box-shadow:0 0 20px rgba(16,185,129,.4);animation:pulse 2s infinite}
@keyframes pulse{0%,100%{box-shadow:0 0 20px rgba(16,185,129,.4)}50%{box-shadow:0 0 30px rgba(16,185,129,.6)}}
h1{color:#f8fafc;font-size:1.5rem;font-weight:700;margin:0 0 1rem}
p{color:#94a3b8;font-size:.9rem;line-height:1.6;margin:0}
</style></head><body><div class="bg"></div>
<div class="card"><div class="check"><svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="white" stroke-width="3"><polyline points="4 12 9 17 20 6"/></svg></div>
<h1>Conectado a Google Drive</h1>
<p>Ya podés cerrar esta pestaña y volver a la aplicación.</p>
</div></body></html>`
}

// errorHTML es la página de error (Google rechazó el login).
func errorHTML(code, description string) string {
	detail := ""
	if description != "" {
		detail = `<p style="margin-top:.75rem;color:#64748b;font-size:.8rem">` + escapeHTML(description) + `</p>`
	}
	return `<!DOCTYPE html><html lang="es"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>No se pudo conectar</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;
background:#0f172a;font-family:system-ui,-apple-system,'SF Pro Text',sans-serif;overflow:hidden}
.card{position:relative;background:rgba(30,41,59,.8);backdrop-filter:blur(20px);
border:1px solid rgba(255,255,255,.1);border-radius:24px;padding:3rem 2.5rem;text-align:center;
max-width:420px;width:90%;box-shadow:0 25px 50px -12px rgba(0,0,0,.5);animation:slideUp .6s ease-out}
@keyframes slideUp{from{opacity:0;transform:translateY(20px)}to{opacity:1;transform:translateY(0)}}
.mark{width:80px;height:80px;margin:0 auto 1.5rem;background:linear-gradient(135deg,#ef4444,#dc2626);
border-radius:50%;display:flex;align-items:center;justify-content:center;
box-shadow:0 0 20px rgba(239,68,68,.4)}
h1{color:#f8fafc;font-size:1.5rem;font-weight:700;margin:0 0 1rem}
p{color:#94a3b8;font-size:.9rem;line-height:1.6;margin:0}
code{color:#f8fafc;background:rgba(255,255,255,.08);padding:.15rem .4rem;border-radius:6px;font-size:.85rem}
</style></head><body>
<div class="card"><div class="mark"><svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="white" stroke-width="3"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></div>
<h1>No se pudo iniciar sesión</h1>
<p>Google devolvió el error <code>` + escapeHTML(code) + `</code>.</p>` + detail + `
</div></body></html>`
}

// escapeHTML escapa los caracteres básicos del HTML.
func escapeHTML(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch r {
		case '&':
			out = append(out, '&', 'a', 'm', 'p', ';')
		case '<':
			out = append(out, '&', 'l', 't', ';')
		case '>':
			out = append(out, '&', 'g', 't', ';')
		case '"':
			out = append(out, '&', 'q', 'u', 'o', 't', ';')
		case '\'':
			out = append(out, '&', '#', '3', '9', ';')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
