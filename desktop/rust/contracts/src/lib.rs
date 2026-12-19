use serde::{Deserialize, Serialize};

pub const SCHEMA_VERSION: u32 = 1;

#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct Envelope<T> {
    pub schema_version: u32,
    pub session_id: String,
    pub generation: u64,
    pub sequence: u64,
    pub payload: T,
}

#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(tag = "event", rename_all = "camelCase")]
pub enum SessionEvent {
    State {
        state: SessionState,
        #[serde(default)]
        cleanup_confirmed: Option<bool>,
    },
    Error {
        code: String,
        #[serde(default)]
        retryable: bool,
    },
    Ended {
        cleanup_confirmed: bool,
        stopped: bool,
        #[serde(default)]
        error: Option<String>,
    },
}

#[derive(Clone, Copy, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub enum SessionState {
    Preparing,
    Authenticating,
    Connecting,
    Connected,
    Reconnecting,
    Disconnecting,
    Idle,
    Failed,
}

impl Envelope<SessionEvent> {
    pub fn is_valid_for(&self, session_id: &str, previous_generation: u64, previous_sequence: u64) -> bool {
        self.schema_version == SCHEMA_VERSION
            && self.session_id == session_id
            && self.generation >= previous_generation
            && self.generation <= previous_generation.saturating_add(1)
            && self.sequence > previous_sequence
    }
}

