package appdata

// HasAuthApp ports has_auth_app (utils/auth_app.ts): whether the project has its auth API app
// (<app>_auth), the app add_auth creates.
func HasAuthApp(a AppData) bool { return exists(a.AuthAppDir) }
