#[path = "../../../core/session.rs"]
pub mod legacy_session;

use geekoctunnel_contracts::{Envelope, SessionEvent, SessionState, SCHEMA_VERSION};
use serde_json::Value;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct CleanupState {
    pub confirmed: bool,
    pub generation: u64,
}

impl CleanupState {
    pub fn observe(&mut self, event: &Envelope<SessionEvent>) {
        if event.payload_is_preparing() {
            self.confirmed = false;
            self.generation = event.generation;
        }
        if let Some(confirmed) = event.cleanup_confirmation() {
            self.confirmed = confirmed;
            self.generation = event.generation;
        }
    }
}

pub fn validate_event(value: &Value, session_id: &str, generation: u64, sequence: u64) -> bool {
    let Some(event) = value.get("event").and_then(Value::as_str) else { return false };
    let Some(id) = value.get("sessionId").and_then(Value::as_str) else { return false };
    let schema = value.get("schemaVersion").and_then(Value::as_u64).unwrap_or_default();
    let next_generation = value.get("generation").and_then(Value::as_u64).unwrap_or_default();
    let next_sequence = value.get("sequence").and_then(Value::as_u64).unwrap_or_default();
    schema == u64::from(SCHEMA_VERSION)
        && !event.is_empty()
        && id == session_id
        && next_generation >= generation
        && next_generation <= generation.saturating_add(1)
        && next_sequence > sequence
}

pub fn cleanup_after_event(previous: bool, event: &Value) -> bool {
    if event.get("event").and_then(Value::as_str) != Some("state") {
        return previous;
    }
    if event.get("state").and_then(Value::as_str) == Some("preparing") {
        return false;
    }
    event.get("cleanupConfirmed").and_then(Value::as_bool).unwrap_or(previous)
}

trait EventCleanupExt {
    fn payload_is_preparing(&self) -> bool;
    fn cleanup_confirmation(&self) -> Option<bool>;
}

impl EventCleanupExt for Envelope<SessionEvent> {
    fn payload_is_preparing(&self) -> bool {
        matches!(self.payload, SessionEvent::State { state: SessionState::Preparing, .. })
    }

    fn cleanup_confirmation(&self) -> Option<bool> {
        match &self.payload {
            SessionEvent::State { cleanup_confirmed, .. } => *cleanup_confirmed,
            SessionEvent::Ended { cleanup_confirmed, .. } => Some(*cleanup_confirmed),
            _ => None,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn a_new_generation_cannot_reuse_previous_cleanup_confirmation() {
        let clean = cleanup_after_event(false, &json!({
            "event": "state", "state": "idle", "cleanupConfirmed": true
        }));
        assert!(clean);
        let clean = cleanup_after_event(clean, &json!({
            "event": "state", "state": "preparing", "generation": 2
        }));
        assert!(!clean);
        assert!(!cleanup_after_event(clean, &json!({
            "event": "state", "state": "connected", "generation": 2
        })));
    }

    #[test]
    fn stale_or_duplicate_events_are_rejected() {
        let event = json!({
            "schemaVersion": 1, "sessionId": "s", "generation": 1,
            "sequence": 2, "event": "state", "state": "connected"
        });
        assert!(validate_event(&event, "s", 1, 1));
        assert!(!validate_event(&event, "s", 1, 2));
        assert!(!validate_event(&event, "other", 1, 1));
        assert!(!validate_event(&event, "s", 3, 1));
    }

    #[test]
    fn terminal_cleanup_is_only_valid_when_the_session_process_exits() {
        assert!(!legacy_session::confirmed_cleanup(true, false));
        assert!(legacy_session::confirmed_cleanup(true, true));
    }
}

