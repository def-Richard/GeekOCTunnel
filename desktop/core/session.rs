use serde_json::{json, Value};
use std::time::Duration;
use tokio::{
    io::{AsyncBufReadExt, AsyncWriteExt, BufReader},
    sync::mpsc,
};

pub const LIMIT: usize = 65536;
pub fn uuid(value: &str) -> bool {
    value.len() == 36
        && value.bytes().enumerate().all(|(i, c)| {
            if [8, 13, 18, 23].contains(&i) {
                c == b'-'
            } else {
                c.is_ascii_hexdigit() && !c.is_ascii_uppercase()
            }
        })
}

async fn read_event(
    reader: &mut BufReader<tokio::process::ChildStdout>,
) -> Result<Option<Value>, &'static str> {
    use tokio::io::AsyncReadExt;
    let mut bytes = Vec::new();
    (&mut *reader)
        .take((LIMIT + 1) as u64)
        .read_until(b'\n', &mut bytes)
        .await
        .map_err(|_| "session_read_failed")?;
    if bytes.is_empty() {
        return Ok(None);
    }
    if bytes.len() > LIMIT || bytes.last() != Some(&b'\n') {
        return Err("invalid_session_event");
    }
    serde_json::from_slice(&bytes)
        .map(Some)
        .map_err(|_| "invalid_session_event")
}

pub fn cleanup_after_event(previous: bool, event: &Value) -> bool {
    if event["event"] != "state" {
        return previous;
    }
    if event["state"] == "preparing" {
        return false;
    }
    event["cleanupConfirmed"].as_bool().unwrap_or(previous)
}

fn shorten_stop_deadline(current: &mut Option<tokio::time::Instant>, after: Duration) {
    let deadline = tokio::time::Instant::now() + after;
    if current.is_none_or(|existing| existing > deadline) {
        *current = Some(deadline);
    }
}

pub fn confirmed_cleanup(network_cleanup: bool, process_exited: bool) -> bool {
    network_cleanup && process_exited
}

pub struct Outcome {
    pub clean: bool,
    pub sequence: u64,
    pub generation: u64,
    pub stopped: bool,
    pub error: Option<&'static str>,
}

pub async fn supervise(
    id: &str,
    start: Value,
    mut child: tokio::process::Child,
    mut commands: mpsc::Receiver<Value>,
    mut publish: impl FnMut(Value),
) -> Outcome {
    let mut clean = false;
    let mut sequence = 0_u64;
    let mut generation = 1_u64;
    let mut stopped = false;
    let mut terminal = false;
    let outcome: Result<(), &'static str> = async {
        let mut input = child.stdin.take().ok_or("session_start_failed")?;
        let mut output = BufReader::new(child.stdout.take().ok_or("session_start_failed")?);
        let start = start.to_string() + "\n";
        input.write_all(start.as_bytes()).await.map_err(|_| "session_start_failed")?;
        let mut stop_deadline: Option<tokio::time::Instant> = None;
        // Keep the read future alive across command arrivals: read_until is not cancellation safe.
        let mut next = Box::pin(read_event(&mut output));
        loop {
            tokio::select! {
                value = &mut next => {
                    let Some(event) = value? else { break; };
                    let next_generation = event["generation"].as_u64().unwrap_or(0);
                    if event["schemaVersion"] != 1 || event["sessionId"] != id || next_generation < generation || next_generation > generation + 1
                        || event["sequence"].as_u64().unwrap_or(0) <= sequence { return Err("invalid_session_event"); }
                    sequence = event["sequence"].as_u64().unwrap_or(0);
                    generation = next_generation;
                    clean=cleanup_after_event(clean,&event);
                    terminal=event["event"]=="state" && event["cleanupConfirmed"].is_boolean()
                        && matches!(event["state"].as_str(),Some("idle"|"failed"));
                    if terminal { shorten_stop_deadline(&mut stop_deadline, Duration::from_secs(5)); }
                    publish(event);
                    drop(next);
                    next = Box::pin(read_event(&mut output));
                }
                incoming = commands.recv(), if !stopped && !terminal => {
                    let request = incoming.unwrap_or_else(|| json!({"action":"stop", "sessionId":id}));
                    if request["action"] == "stop" && stop_deadline.is_none() {
                        stopped=true;
                        stop_deadline = Some(tokio::time::Instant::now() + Duration::from_secs(25));
                    }
                    let mut bytes = (request.to_string() + "\n").into_bytes();
                    let result = tokio::time::timeout(Duration::from_secs(2), input.write_all(&bytes)).await;
                    bytes.fill(0);
                    match result {
                        Ok(Ok(()))=>(),
                        Ok(Err(error)) if error.kind()==std::io::ErrorKind::BrokenPipe=>{
                            stop_deadline.get_or_insert(tokio::time::Instant::now()+Duration::from_secs(5));
                        }
                        _=>return Err("session_write_failed"),
                    }
                }
                _ = async {
                    match stop_deadline {
                        Some(deadline) => tokio::time::sleep_until(deadline).await,
                        None => std::future::pending::<()>().await,
                    }
                } => { return Err("session_stop_timeout"); }
            }
        }
        drop(input);
        tokio::time::timeout(Duration::from_secs(5), child.wait()).await.map_err(|_| "session_stop_timeout")?
            .map_err(|_| "session_failed")?;
        Ok(())
    }.await;
    if outcome.is_err() {
        let _ = child.kill().await;
        let _ = child.wait().await;
    }
    clean = confirmed_cleanup(clean, outcome.is_ok());
    Outcome {
        clean,
        sequence,
        generation,
        stopped,
        error: outcome.err(),
    }
}
