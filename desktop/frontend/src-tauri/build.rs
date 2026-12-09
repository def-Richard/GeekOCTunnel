include!("../../platform/windows/embed_runtime.rs");

fn main() {
    if std::env::var("CARGO_CFG_TARGET_OS").as_deref() == Ok("windows") { embed_windows_runtime(std::path::Path::new("resources/native")); }
    tauri_build::try_build(
        tauri_build::Attributes::new().app_manifest(
            tauri_build::AppManifest::new().commands(&["desktop_request", "vpn_start", "vpn_send", "vpn_snapshot", "vpn_clear_log", "desktop_preferences", "desktop_close_action", "desktop_set_close_behavior", "desktop_save_preferences", "desktop_release_ready"]),
        ),
    ).expect("Tauri build configuration failed");
}
