include!("../platform/windows/embed_runtime.rs");
fn main() {
    println!("cargo:rerun-if-env-changed=GEEKOC_NATIVE_DIR");
    let icon = std::env::var("GEEKOC_ICON_RES").expect("compiled Windows icon resource");
    println!("cargo:rerun-if-env-changed=GEEKOC_ICON_RES");
    println!("cargo:rerun-if-changed={icon}");
    println!("cargo:rustc-link-arg={icon}");
    embed_windows_runtime(std::path::Path::new(&std::env::var_os("GEEKOC_NATIVE_DIR").expect("Set GEEKOC_NATIVE_DIR to the prepared payload")));
}
