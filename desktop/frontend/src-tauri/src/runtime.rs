use sha2::{Digest, Sha256};
use std::{
    fs::{self, File, OpenOptions}, io::{self, Read, Write},
    os::windows::fs::{MetadataExt, OpenOptionsExt}, path::{Path, PathBuf},
};

include!(concat!(env!("OUT_DIR"), "/native_payload.rs"));

fn plain(path: &Path) -> io::Result<fs::Metadata> {
    let meta = fs::symlink_metadata(path)?;
    if meta.file_attributes() & 0x400 != 0 { // FILE_ATTRIBUTE_REPARSE_POINT includes junctions.
        return Err(io::Error::new(io::ErrorKind::PermissionDenied, "unexpected runtime link"));
    }
    Ok(meta)
}

fn file_hash(path: &Path) -> io::Result<String> {
    if !plain(path)?.is_file() { return Err(io::Error::other("unexpected runtime entry")); }
    let mut sha = Sha256::new();
    io::copy(&mut File::open(path)?, &mut sha)?;
    Ok(format!("{:x}", sha.finalize()))
}

fn hex_name(name: &str, length: usize) -> bool {
    name.len() == length && name.bytes().all(|c| c.is_ascii_digit() || (b'a'..=b'f').contains(&c))
}

// The digest is the same sorted name + SHA-256 construction used by build.rs and older releases.
fn bundle_digest(dir: &Path) -> io::Result<String> {
    plain(dir)?;
    let mut files = fs::read_dir(dir)?.map(|e| e.map(|e| e.file_name())).collect::<io::Result<Vec<_>>>()?;
    files.sort();
    let mut digest = Sha256::new();
    for name in files {
        if name == ".revision" { continue; }
        let name = name.to_str().ok_or_else(|| io::Error::other("invalid runtime name"))?;
        digest.update(name.as_bytes());
        digest.update(file_hash(&dir.join(name))?.as_bytes());
    }
    Ok(format!("{:x}", digest.finalize()))
}

fn revision(dir: &Path) -> io::Result<String> {
    let marker = dir.join(".revision");
    if plain(&marker)?.len() != 64 { return Err(io::Error::other("invalid runtime revision")); }
    fs::read_to_string(marker)
}

// Check the entire flat directory before touching any member. A running Core or mapped DLL
// denies exclusive write access; retry at the next startup after its owner exits.
fn removable_files(dir: &Path) -> io::Result<Vec<PathBuf>> {
    plain(dir)?;
    let mut paths = Vec::new();
    for entry in fs::read_dir(dir)? {
        let path = entry?.path();
        if !plain(&path)?.is_file() { return Err(io::Error::other("unexpected runtime entry")); }
        OpenOptions::new().write(true).share_mode(0).open(&path)?;
        paths.push(path);
    }
    Ok(paths)
}

fn remove_flat(dir: &Path) -> io::Result<()> {
    for path in removable_files(dir)? { fs::remove_file(path)?; }
    fs::remove_dir(dir)
}

fn cleanup_legacy(base: &Path) {
    let root = base.join("runtime");
    if plain(base).is_err() || plain(&root).is_err() { return; }
    let Ok(entries) = fs::read_dir(&root) else { return };
    for entry in entries.flatten() {
        let dir = entry.path();
        let name = entry.file_name();
        let Some(name) = name.to_str() else { continue };
        if hex_name(name, 64) && plain(&dir).is_ok() && dir.join("geekoctunnel-bridge.exe").is_file()
            && !dir.join(".revision").exists() && bundle_digest(&dir).is_ok_and(|hash| hash == name) {
            let _ = remove_flat(&dir);
        }
    }
    let _ = fs::remove_dir(root); // Only succeeds when empty.
}

pub fn cleanup_previous(exe: &Path) {
    let Some(parent) = exe.parent() else { return };
    if !exe.file_name().and_then(|n| n.to_str()).is_some_and(|n| n.eq_ignore_ascii_case("GeekOCTunnel.exe")) { return; }
    let dir = parent.join(".previous");
    if plain(parent).is_err() || plain(&dir).is_err() { return; }
    let Ok(entries) = fs::read_dir(&dir) else { return };
    for entry in entries.flatten() {
        let name = entry.file_name();
        let token = name.to_str().and_then(|n| n.strip_prefix("GeekOCTunnel-")).and_then(|n| n.strip_suffix(".exe"));
        if token.is_some_and(|t| hex_name(t, 32)) && plain(&entry.path()).is_ok_and(|m| m.is_file())
            && OpenOptions::new().write(true).share_mode(0).open(entry.path()).is_ok() {
            let _ = fs::remove_file(entry.path());
        }
    }
    let _ = fs::remove_dir(dir);
}

fn clear_staging(dir: &Path) -> io::Result<()> {
    // A killed extraction can leave a partial staging area. Only remove known payload names.
    if dir.try_exists()? {
        for path in removable_files(dir)? {
            let name = path.file_name().and_then(|n| n.to_str()).unwrap_or("");
            if name != ".revision" && !FILES.iter().any(|f| f.0 == name) {
                return Err(io::Error::other("unrecognized staging file"));
            }
        }
        remove_flat(dir)?;
    }
    Ok(())
}

fn stage(dir: &Path) -> io::Result<()> {
    clear_staging(dir)?;
    fs::create_dir(dir)?;
    for (name, compressed, hash, size) in FILES {
        let path = dir.join(name);
        let mut file = File::create_new(&path)?;
        let mut decoder = flate2::read::GzDecoder::new(*compressed).take(size + 1);
        if io::copy(&mut decoder, &mut file)? != *size { return Err(io::Error::other("invalid embedded size")); }
        file.flush()?;
        drop(file);
        if file_hash(&path)? != *hash { return Err(io::Error::other("invalid embedded hash")); }
    }
    fs::write(dir.join(".revision"), REVISION)
}

pub fn extract(base: &Path, legacy: &Path) -> io::Result<PathBuf> {
    fs::create_dir_all(base)?;
    plain(base)?;
    // Short-lived exclusive Windows handle, automatically removed on normal exit or crash.
    let _lock = OpenOptions::new().write(true).create_new(true).share_mode(0)
        .custom_flags(0x04000000).open(base.join(".runtime-update.lock"))?; // FILE_FLAG_DELETE_ON_CLOSE
    let current = base.join("Runtime");
    let pending = base.join("Runtime.pending");
    let previous = base.join("Runtime.previous");
    if previous.try_exists()? {
        plain(&previous)?;
        if bundle_digest(&previous)? != revision(&previous)? { return Err(io::Error::other("unrecognized previous runtime")); }
        if !current.try_exists()? { fs::rename(&previous, &current)?; }
    }
    let existing = if current.try_exists()? {
        plain(&current)?;
        let hash = bundle_digest(&current)?;
        if hash != revision(&current)? { return Err(io::Error::other("native_runtime_invalid")); }
        Some(hash)
    } else { None };
    // Once the active copy is verified, a retired copy can enter the disposable
    // staging slot. A crash during file-by-file deletion cannot invalidate rollback.
    if previous.try_exists()? {
        clear_staging(&pending)?;
        fs::rename(&previous, &pending)?;
        remove_flat(&pending)?;
    }
    if existing.as_deref() != Some(REVISION) {
        stage(&pending)?;
        if existing.is_some() {
            removable_files(&current)?;
            fs::rename(&current, &previous)?;
        }
        if let Err(error) = fs::rename(&pending, &current) {
            if existing.is_some() { fs::rename(&previous, &current)?; }
            return Err(error);
        }
        if existing.is_some() {
            fs::rename(&previous, &pending)?;
            remove_flat(&pending)?;
        }
    } else {
        clear_staging(&pending)?;
    }
    cleanup_legacy(legacy);
    Ok(current)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::atomic::{AtomicU32, Ordering};

    struct Lab(PathBuf);
    impl Lab {
        fn new() -> Self {
            static NEXT: AtomicU32 = AtomicU32::new(0);
            let dir = std::env::temp_dir().join(format!("geekoc-layout-{}-{}",
                std::process::id(), NEXT.fetch_add(1, Ordering::Relaxed)));
            fs::create_dir(&dir).unwrap();
            Self(dir)
        }
    }
    impl Drop for Lab { fn drop(&mut self) { let _ = fs::remove_dir_all(&self.0); } }

    #[test]
    fn stable_path_handles_upgrades_interruption_and_corruption() {
        let lab = Lab::new();
        let base = lab.0.join("GeekOCTunnel");
        let legacy = lab.0.join("legacy");
        let dir = extract(&base, &legacy).unwrap();
        assert_eq!(dir, base.join("Runtime"));
        let mut bridge = std::process::Command::new(dir.join("geekoctunnel-bridge.exe"))
            .arg("--smoke-test").stdin(std::process::Stdio::piped()).stdout(std::process::Stdio::piped())
            .spawn().unwrap();
        bridge.stdin.take().unwrap().write_all(br#"{"schemaVersion":1,"requestId":"migration-test","operation":"snapshot"}"#).unwrap();
        let output = bridge.wait_with_output().unwrap();
        assert!(output.status.success());
        assert_eq!(serde_json::from_slice::<serde_json::Value>(&output.stdout).unwrap()["ok"], true);
        let core = dir.join("geekoctunnel-core.exe");
        let before = fs::metadata(&core).unwrap().modified().unwrap();
        assert_eq!(extract(&base, &legacy).unwrap(), dir);
        assert_eq!(fs::metadata(&core).unwrap().modified().unwrap(), before);
        fs::write(&core, b"corrupt").unwrap();
        assert!(extract(&base, &legacy).is_err());

        // Turn it into a valid older revision, then interrupt the switch after the first rename.
        fs::write(dir.join(".revision"), bundle_digest(&dir).unwrap()).unwrap();
        fs::rename(&dir, base.join("Runtime.previous")).unwrap();
        assert_eq!(extract(&base, &legacy).unwrap(), dir);
        assert_eq!(bundle_digest(&dir).unwrap(), REVISION);
        assert_eq!(fs::read_dir(base).unwrap().count(), 1);
    }

    #[test]
    fn legacy_cleanup_preserves_locked_and_unrecognized_entries() {
        let lab = Lab::new();
        let root = lab.0.join("runtime");
        let scratch = root.join("scratch");
        fs::create_dir_all(&scratch).unwrap();
        fs::write(scratch.join("geekoctunnel-bridge.exe"), b"old bridge").unwrap();
        fs::write(scratch.join("geekoctunnel-core.exe"), b"old core").unwrap();
        let old = root.join(bundle_digest(&scratch).unwrap());
        fs::rename(scratch, &old).unwrap();
        let foreign = root.join("a".repeat(64));
        fs::create_dir(&foreign).unwrap();
        fs::write(foreign.join("keep"), b"user file").unwrap();
        let busy = OpenOptions::new().read(true).share_mode(1).open(old.join("geekoctunnel-core.exe")).unwrap();
        cleanup_legacy(&lab.0);
        assert_eq!(fs::read_dir(&old).unwrap().count(), 2);
        drop(busy);
        cleanup_legacy(&lab.0);
        assert!(!old.exists());
        assert!(foreign.join("keep").is_file());
    }

    #[test]
    fn previous_cleanup_only_reclaims_inactive_delivery_copies() {
        let lab = Lab::new();
        let dir = lab.0.join(".previous");
        fs::create_dir(&dir).unwrap();
        let exe = lab.0.join("GeekOCTunnel.exe");
        let old = dir.join(format!("GeekOCTunnel-{}.exe", "b".repeat(32)));
        fs::write(&old,b"fixture").unwrap();
        fs::write(dir.join("keep.exe"),b"fixture").unwrap();
        let handle = OpenOptions::new().read(true).share_mode(1).open(&old).unwrap();
        cleanup_previous(&exe);
        assert!(old.exists());
        drop(handle);
        cleanup_previous(&exe);
        assert!(!old.exists());
        assert!(dir.join("keep.exe").exists());
    }
}
