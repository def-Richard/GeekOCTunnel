#![windows_subsystem = "windows"]
#[path = "../../frontend/src-tauri/src/runtime.rs"]
mod runtime;
use std::{env, io, path::PathBuf, process::Command};
fn launch() -> io::Result<()> {
    let base = PathBuf::from(env::var_os("LOCALAPPDATA").ok_or_else(|| io::Error::other("Missing LOCALAPPDATA"))?);
    let runtime = runtime::extract(&base.join("GeekOCTunnel"), &base.join("io.github.def-richard.geekoctunnel.desktop-preview"))?;
    runtime::cleanup_previous(&env::current_exe()?);
    let status = Command::new(runtime.join("GeekOCTunnel-UI.exe")).status()?;
    if status.success() {
        Ok(())
    } else {
        Err(io::Error::other(format!("GeekOCTunnel UI exited with {status}")))
    }
}
fn main() { if let Err(err)=launch(){
    #[link(name="user32")] extern "system" {fn MessageBoxW(hwnd:usize,text:*const u16,title:*const u16,kind:u32)->i32;}
    let wide=|text:&str| text.encode_utf16().chain(Some(0)).collect::<Vec<_>>();
    unsafe {MessageBoxW(0,wide(&format!("无法启动 GeekOCTunnel，请退出旧版后重试。\n{err}")).as_ptr(),wide("GeekOCTunnel").as_ptr(),16);}
    std::process::exit(1);
}}
