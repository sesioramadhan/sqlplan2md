# plan2md (GenAlpha UI)

Go host (jchv/go-webview2, same pinned versions as the original build) + one embedded HTML page.
The SQL / ShowPlan parsing JavaScript is unchanged from the original exe.

- `main.go`  window creation, embedded UI
- `win.go`   Per-Monitor V2 DPI, auto-fit window size, WM_DPICHANGED, min-size, title-bar colour
- `ui/`      `template.html` + `fonts/` (OFL, subset, inlined) + `app.js.html` (original script) -> `index.html` via `build_ui.py`
- `plan2md.rc` / `plan2md.manifest` / `app.ico` / `rsrc_windows_amd64.syso`  icon, version info, DPI manifest

Build on Windows: run `build.bat`. Rebuild the .syso after editing the .rc/.manifest
(MinGW: `windres -F pe-x86-64 -O coff -o rsrc_windows_amd64.syso plan2md.rc`, or use go-winres).
Fonts: Bricolage Grotesque, DM Sans, DM Mono - SIL OFL 1.1 (see ui/fonts/licenses).

## Database-name redaction (default ON)
In `ui/app.js.html`: `REDACT_DB_NAMES = true`. Names come from `Database="..."` in the plan XML, plus `USE x` and
`[x].[s].[o]` in the SQL. Replaced in the final Markdown as first 3 chars + `Redacted` (`[itgr]` -> `[itgRedacted]`).
System DBs (master, model, msdb, tempdb) are left as is. Set the constant to `false` and rebuild `ui/index.html` to disable.
