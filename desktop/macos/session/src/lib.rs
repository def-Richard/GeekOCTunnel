//! The MyGo host passes commands and consumes events. This library owns the core processes.
#[path = "../../../core/session.rs"]
mod session;
use serde_json::{json, Value};
use std::{
    collections::HashMap,
    ffi::{c_char, CStr},
    process::Stdio,
    sync::{
        mpsc::{sync_channel, Receiver, SyncSender},
        LazyLock, Mutex,
    },
};
use tokio::{runtime::Runtime, sync::mpsc};

struct Active {
    profile: String,
    commands: Option<mpsc::Sender<Value>>,
}
#[derive(Default)]
struct Sessions {
    active: HashMap<String, Active>,
    closing: bool,
    cleanup_failed: bool,
}
static SESSIONS: LazyLock<Mutex<Sessions>> = LazyLock::new(Default::default);
static EVENTS: LazyLock<(SyncSender<Vec<u8>>, Mutex<Receiver<Vec<u8>>>)> = LazyLock::new(|| {
    let (tx, rx) = sync_channel(128);
    (tx, Mutex::new(rx))
});
static RUNTIME: LazyLock<std::io::Result<Runtime>> = LazyLock::new(|| {
    tokio::runtime::Builder::new_multi_thread()
        .worker_threads(2)
        .enable_all()
        .build()
});

fn publish(profile: &str, event: Value) {
    let data = json!({"profileId":profile,"event":event})
        .to_string()
        .into_bytes();
    let _ = EVENTS.0.send(data);
}
fn start(request: Value) -> Result<(), &'static CStr> {
    let id = request["sessionId"]
        .as_str()
        .filter(|s| session::uuid(s))
        .ok_or(c"invalid_request")?
        .to_owned();
    let profile = request["profileId"]
        .as_str()
        .filter(|s| !s.is_empty() && s.len() <= 64)
        .ok_or(c"invalid_request")?
        .to_owned();
    if request["schemaVersion"] != 1
        || ["autoReconnect", "ignoreCertificateErrors", "promptLogin"]
            .iter()
            .any(|k| !request[k].is_boolean())
    {
        return Err(c"invalid_request");
    }
    let rt = RUNTIME.as_ref().map_err(|_| c"session_start_failed")?;
    let core = std::env::current_exe()
        .map_err(|_| c"vpn_backend_unavailable")?;
    let directory = core.parent().ok_or(c"vpn_backend_unavailable")?;
    #[cfg(target_os="linux")]
    let directory = directory.join("native");
    let core = directory.join(if cfg!(windows) { "geekoctunnel-core.exe" } else { "geekoctunnel-core" });
    let mut sessions = SESSIONS.lock().unwrap();
    if sessions.closing
        || sessions.active.len() >= 8
        || sessions.active.contains_key(&id)
        || sessions.active.values().any(|s| s.profile == profile)
    {
        return Err(c"session_busy");
    }
    let _entered = rt.enter();
    let mut command = tokio::process::Command::new(core);
    #[cfg(windows)]
    command.creation_flags(0x08000000);
    let child = command.stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .kill_on_drop(true)
        .spawn()
        .map_err(|_| c"vpn_backend_unavailable")?;
    let (tx, rx) = mpsc::channel(16);
    sessions.active.insert(
        id.clone(),
        Active {
            profile: profile.clone(),
            commands: Some(tx),
        },
    );
    rt.spawn(async move{
        let result=session::supervise(&id,request,child,rx,|event|publish(&profile,event)).await;
        let error=if result.clean {result.error.unwrap_or("")}else{"network_cleanup_unconfirmed"};
        // Remove before publishing ended so the UI can immediately start the same profile.
        let mut sessions=SESSIONS.lock().unwrap();
        sessions.active.remove(&id);
        if sessions.closing && !result.clean {sessions.cleanup_failed=true;}
        publish(&profile,json!({"schemaVersion":1,"event":"ended","sessionId":id,"sequence":result.sequence+1,"generation":result.generation,"cleanupConfirmed":result.clean,"stopped":result.stopped,"error":error}));
        if sessions.closing && sessions.active.is_empty(){
            if sessions.cleanup_failed {sessions.closing=false;sessions.cleanup_failed=false;}else{let _=EVENTS.0.send(Vec::new());}
        }
    });
    Ok(())
}
fn send(request: Value) -> Result<(), &'static CStr> {
    let id = request["sessionId"].as_str().ok_or(c"invalid_request")?;
    let mut sessions = SESSIONS.lock().unwrap();
    let active = sessions.active.get_mut(id).ok_or(c"stale_session")?;
    match request["action"].as_str() {
        Some("stop") => {
            active.commands.take();
            Ok(())
        }
        Some("stats" | "reply") => {
            if let Some(tx) = &active.commands {
                tx.try_send(request).map_err(|_| c"session_busy")?;
            }
            Ok(())
        }
        _ => Err(c"invalid_request"),
    }
}

/// `data` points to `len` bytes owned by the caller for this call only.
#[no_mangle]
pub unsafe extern "C" fn geekoc_session_command(
    starting: bool,
    data: *const u8,
    len: usize,
) -> *const c_char {
    if data.is_null() || len > session::LIMIT {
        return c"invalid_request".as_ptr();
    }
    let result = serde_json::from_slice(std::slice::from_raw_parts(data, len))
        .map_err(|_| c"invalid_request")
        .and_then(if starting { start } else { send });
    result.err().unwrap_or(c"").as_ptr()
}
#[no_mangle]
pub extern "C" fn geekoc_session_close() -> bool {
    let mut sessions = SESSIONS.lock().unwrap();
    sessions.closing = true;
    for s in sessions.active.values_mut() {
        s.commands.take();
    }
    !sessions.active.is_empty()
}
/// One Go event reader supplies a buffer larger than the bounded core frame plus envelope.
#[no_mangle]
pub unsafe extern "C" fn geekoc_session_next(dst: *mut u8, capacity: usize) -> isize {
    if dst.is_null() || capacity < session::LIMIT * 2 {
        return -1;
    }
    let data = EVENTS.1.lock().unwrap().recv().unwrap();
    if data.len() > capacity {
        return -1;
    }
    std::ptr::copy_nonoverlapping(data.as_ptr(), dst, data.len());
    data.len() as isize
}
