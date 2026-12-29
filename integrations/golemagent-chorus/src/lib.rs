//! A local Golem mailbox for a host-owned Chorus application.

use bevy_app::{App, Plugin, Startup, Update};
use bevy_ecs::prelude::*;
use chorus::actor::query::ActorView;
use chorus::chat::PlayerChatted;
use chorus::network::handler::play::PlayerConnectionChanged;
use chorus::player::{
    Player, PlayerCommandsExt, Teleport, health::Health, identity::PlayerIdentity,
};
use chorus::prelude::Vec3;
use chrono::Utc;
use serde_json::{Value, json};
use std::collections::{BTreeSet, VecDeque};
use std::fs::{self, File, OpenOptions};
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};
use uuid::Uuid;

const SCHEMA: &str = "bedrockdebugproxy.golem.v1";
const ADAPTER_SCHEMA: &str = "bedrockdebugproxy.golem.v2";
const ID: &str = "chorus";
const VERSION: &str = "97b309963b2723fac9eb5fd634a595b59a47d4c1";
const PLAYER_ACTIONS: &[&str] = &["state", "position", "isOnline", "isAlive", "teleport"];
const SESSION_ACTIONS: &[&str] = &["capabilities", "list", "subscribe", "events"];
const EVENT_CLASSES: &[&str] = &["PlayerJoinEvent", "PlayerQuitEvent", "PlayerChatEvent"];
const MESSAGE_LIMIT: u64 = 1 << 20;
const JOURNAL_LIMIT: u64 = 64 << 20;
const ENTRY_LIMIT: usize = 4096;

/// Installs the mailbox on the server's update thread. The directory must be
/// private to the operator and server account.
pub struct GolemAgentPlugin {
    directory: PathBuf,
}

impl GolemAgentPlugin {
    pub fn new(directory: impl Into<PathBuf>) -> Self {
        Self {
            directory: directory.into(),
        }
    }
}

#[derive(Resource)]
struct Config(PathBuf);

impl Plugin for GolemAgentPlugin {
    fn build(&self, app: &mut App) {
        app.insert_resource(Config(self.directory.clone()))
            .add_systems(Startup, start)
            .add_systems(Update, (observe, poll).chain());
    }
}

#[derive(Resource)]
struct Agent {
    root: PathBuf,
    boot: String,
    start: Instant,
    next_poll: Instant,
    sequence: u64,
    tick: u64,
    event_sequence: u64,
    events: VecDeque<Value>,
    subscriptions: BTreeSet<String>,
    journal: File,
    journal_bytes: u64,
    active: bool,
}

fn private_dir(path: &Path) -> io::Result<()> {
    if !path.exists() {
        let mut builder = fs::DirBuilder::new();
        #[cfg(unix)]
        {
            use std::os::unix::fs::DirBuilderExt;
            builder.mode(0o700);
        }
        builder.recursive(true).create(path)?;
    }
    let meta = fs::symlink_metadata(path)?;
    if !meta.is_dir() || meta.file_type().is_symlink() {
        return Err(io::Error::other(
            "mailbox must be a directory without a symlink",
        ));
    }
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        if meta.permissions().mode() & 0o077 != 0 {
            return Err(io::Error::other("mailbox must have owner-only permissions"));
        }
    }
    Ok(())
}

fn new_file(path: &Path) -> io::Result<File> {
    let mut opts = OpenOptions::new();
    opts.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        opts.mode(0o600);
    }
    opts.open(path)
}

fn publish(path: &Path, bytes: &[u8]) -> io::Result<()> {
    if bytes.len() as u64 > MESSAGE_LIMIT {
        return Err(io::Error::other("message exceeds 1 MiB"));
    }
    let tmp = path.with_extension(format!("{}.tmp", Uuid::new_v4()));
    let mut file = new_file(&tmp)?;
    file.write_all(bytes)?;
    drop(file);
    fs::rename(tmp, path)
}

impl Agent {
    fn open(root: PathBuf) -> io::Result<Self> {
        private_dir(&root)?;
        for name in ["requests", "responses"] {
            private_dir(&root.join(name))?;
        }
        let lock = root.join("agent.lock");
        drop(new_file(&lock)?);
        let boot = Uuid::new_v4().to_string();
        let result = (|| {
            let journal = new_file(&root.join(format!("journal-{boot}.jsonl")))?;
            let mut agent = Self {
                root: root.clone(),
                boot,
                start: Instant::now(),
                next_poll: Instant::now(),
                sequence: 0,
                tick: 0,
                event_sequence: 0,
                events: VecDeque::new(),
                subscriptions: BTreeSet::new(),
                journal,
                journal_bytes: 0,
                active: true,
            };
            agent.record("ready", json!({"server_revision": VERSION}))?;
            let ready = json!({
                "schema": SCHEMA, "boot": agent.boot, "runtime": "chorus-local/0.1.0",
                "adapter": {"schema": ADAPTER_SCHEMA, "id": ID, "version": "0.1.0",
                    "server": {"name": "Chorus", "version": VERSION},
                    "capabilities": {"player_actions": PLAYER_ACTIONS, "session_actions": SESSION_ACTIONS, "events": true}}
            });
            publish(&root.join("ready.json"), &serde_json::to_vec(&ready)?)?;
            Ok(agent)
        })();
        if result.is_err() {
            let _ = fs::remove_file(lock);
        }
        result
    }

    fn record(&mut self, kind: &str, data: Value) -> io::Result<()> {
        let row = json!({"schema": SCHEMA, "adapter_schema": ADAPTER_SCHEMA, "adapter_id": ID,
            "boot": self.boot, "sequence": self.sequence + 1, "time": Utc::now().to_rfc3339(),
            "elapsed_nano": self.start.elapsed().as_nanos().to_string(), "tick": self.tick,
            "kind": kind, "data": data});
        let mut bytes = serde_json::to_vec(&row)?;
        bytes.push(b'\n');
        if self.journal_bytes + bytes.len() as u64 > JOURNAL_LIMIT {
            return Err(io::Error::other("journal reached 64 MiB"));
        }
        self.journal.write_all(&bytes)?;
        self.journal_bytes += bytes.len() as u64;
        self.sequence += 1;
        Ok(())
    }

    fn event(&mut self, class: &str, player: &str) -> io::Result<()> {
        if !self.subscriptions.contains(class) {
            return Ok(());
        }
        self.event_sequence += 1;
        let event = json!({"sequence": self.event_sequence, "class": class, "player": player});
        self.record("event", event.clone())?;
        self.events.push_back(event);
        if self.events.len() > ENTRY_LIMIT {
            self.events.pop_front();
        }
        Ok(())
    }

    fn fail(&mut self, error: &dyn std::fmt::Display) {
        eprintln!("GolemAgent stopped: {error}");
        self.active = false;
        let _ = fs::remove_file(self.root.join("ready.json"));
    }
}

fn start(mut commands: Commands, config: Res<Config>) {
    match Agent::open(config.0.clone()) {
        Ok(agent) => {
            commands.insert_resource(agent);
        }
        Err(error) => eprintln!("GolemAgent failed to start: {error}"),
    }
}

fn observe(
    mut agent: Option<ResMut<Agent>>,
    mut connections: MessageReader<PlayerConnectionChanged>,
    mut chats: MessageReader<PlayerChatted>,
) {
    let Some(ref mut agent) = agent else { return };
    if !agent.active {
        return;
    }
    for change in connections.read() {
        let (class, name) = match change {
            PlayerConnectionChanged::Joined { name, .. } => ("PlayerJoinEvent", name),
            PlayerConnectionChanged::Quit { name, .. } => ("PlayerQuitEvent", name),
            _ => continue,
        };
        if let Err(error) = agent.event(class, name) {
            agent.fail(&error);
            return;
        }
    }
    for chat in chats.read() {
        if let Err(error) = agent.event("PlayerChatEvent", &chat.sender_name) {
            agent.fail(&error);
            return;
        }
    }
}

fn poll(world: &mut World) {
    let Some(mut agent) = world.remove_resource::<Agent>() else {
        return;
    };
    agent.tick += 1;
    if agent.active && Instant::now() >= agent.next_poll {
        agent.next_poll = Instant::now() + Duration::from_millis(50);
        if let Err(error) = agent.pump(world) {
            agent.fail(&error);
        }
    }
    world.insert_resource(agent);
}

#[derive(Debug)]
struct Failure(&'static str, &'static str);

fn valid_id(name: &str) -> bool {
    Uuid::parse_str(name).is_ok_and(|id| id.to_string() == name)
}

fn bounded_read(path: &Path) -> io::Result<Vec<u8>> {
    let meta = fs::symlink_metadata(path)?;
    if !meta.is_file() || meta.file_type().is_symlink() || meta.len() > MESSAGE_LIMIT {
        return Err(io::Error::other("invalid mailbox file"));
    }
    let mut bytes = Vec::new();
    File::open(path)?
        .take(MESSAGE_LIMIT + 1)
        .read_to_end(&mut bytes)?;
    if bytes.len() as u64 > MESSAGE_LIMIT {
        return Err(io::Error::other("message exceeds 1 MiB"));
    }
    Ok(bytes)
}

impl Agent {
    fn pump(&mut self, world: &mut World) -> io::Result<()> {
        let requests = self.root.join("requests");
        let mut names = Vec::new();
        for entry in fs::read_dir(&requests)? {
            if names.len() >= ENTRY_LIMIT {
                return Err(io::Error::other("request directory exceeds 4096 entries"));
            }
            names.push(entry?.file_name().to_string_lossy().into_owned());
        }
        names.sort();
        let Some(name) = names
            .iter()
            .find(|name| name.strip_suffix(".json").is_some_and(valid_id))
        else {
            return Ok(());
        };
        let id = name.strip_suffix(".json").unwrap();
        let response_path = self.root.join("responses").join(name);
        let claimed = requests.join(format!("{name}.claimed"));
        if claimed.exists() || response_path.exists() {
            return Err(io::Error::other("duplicate transport ID"));
        }
        fs::rename(requests.join(name), &claimed)?;
        let msg: Value = match bounded_read(&claimed)
            .and_then(|bytes| serde_json::from_slice(&bytes).map_err(io::Error::other))
        {
            Ok(msg) => msg,
            Err(_) => {
                self.record("request.rejected", json!({"transport_id": id}))?;
                return Ok(());
            }
        };
        self.record("request", msg.clone())?;
        let request = &msg["request"];
        let caller = request["id"].as_str().unwrap_or("");
        let mut response = json!({"schema": ADAPTER_SCHEMA, "adapter_id": ID,
            "boot": self.boot, "transport_id": id, "id": caller, "tick": self.tick});
        let now = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map_err(io::Error::other)?
            .as_millis();
        let result = if msg["schema"] != ADAPTER_SCHEMA
            || msg["adapter_id"] != ID
            || msg["boot"] != self.boot
            || msg["transport_id"] != id
        {
            Err(Failure(
                "identity_mismatch",
                "Request belongs to another boot or adapter",
            ))
        } else if !msg["deadline_unix_ms"]
            .as_u64()
            .is_some_and(|d| u128::from(d) > now)
        {
            Err(Failure("deadline_exceeded", "Request deadline expired"))
        } else if msg["deadline_unix_ms"]
            .as_u64()
            .is_some_and(|d| u128::from(d) > now + 600_000)
            || caller.is_empty()
            || caller.len() > 32768
            || !request["op"].is_string()
        {
            Err(Failure("invalid_argument", "Invalid request"))
        } else if requests.join(format!("{id}.cancel")).exists() {
            Err(Failure("cancelled", "Request cancelled"))
        } else {
            self.execute(world, request)
        };
        match result {
            Ok(value) => {
                response["ok"] = json!(true);
                response["result"] = value;
            }
            Err(Failure(code, message)) => {
                response["ok"] = json!(false);
                response["error"] = json!(message);
                response["failure"] = json!({"code": code, "message": message});
            }
        }
        self.record("response", response.clone())?;
        publish(&response_path, &serde_json::to_vec(&response)?)
    }

    fn execute(&mut self, world: &mut World, request: &Value) -> Result<Value, Failure> {
        let op = request["op"].as_str().unwrap_or("");
        let args = request
            .get("args")
            .filter(|v| !v.is_null())
            .cloned()
            .unwrap_or_else(|| json!({}));
        let allowed: &[&str] = match op {
            "capabilities" | "list" | "state" | "position" | "isOnline" | "isAlive" => &[],
            "subscribe" => &["class"],
            "events" => &["after"],
            "teleport" => &["x", "y", "z"],
            _ => return Err(Failure("unsupported_action", "Unsupported adapter action")),
        };
        let invalid = || Failure("invalid_argument", "Invalid action arguments");
        if !args
            .as_object()
            .is_some_and(|a| a.keys().all(|k| allowed.contains(&k.as_str())))
        {
            return Err(invalid());
        }
        match op {
            "capabilities" => {
                return Ok(json!({"runtime": "chorus-local/0.1.0",
                "evidence": "server_side_simulation", "action_schema": "urn:bedrock-engineering-suite:golem:actions:1",
                "player_actions": PLAYER_ACTIONS, "session_actions": SESSION_ACTIONS,
                "limitations": ["Existing player entities only; no simulated spawn"]}));
            }
            "subscribe" => {
                let class = args["class"]
                    .as_str()
                    .filter(|s| EVENT_CLASSES.contains(s))
                    .ok_or_else(invalid)?;
                self.subscriptions.insert(class.to_owned());
                return Ok(json!({"class": class, "after": self.event_sequence}));
            }
            "events" => {
                let after = if args.get("after").is_some() {
                    args["after"].as_u64().ok_or_else(invalid)?
                } else {
                    0
                };
                if self
                    .events
                    .front()
                    .and_then(|v| v["sequence"].as_u64())
                    .is_some_and(|n| after < n - 1)
                {
                    return Err(Failure("invalid_argument", "Event cursor expired"));
                }
                return Ok(
                    json!({"next": self.event_sequence, "events": self.events.iter()
                    .filter(|v| v["sequence"].as_u64().is_some_and(|n| n > after)).collect::<Vec<_>>()}),
                );
            }
            "list" => {
                let mut query = world.query_filtered::<&PlayerIdentity, With<Player>>();
                let mut names: Vec<_> = query.iter(world).map(|p| p.name().to_owned()).collect();
                names.sort();
                return Ok(json!(names));
            }
            _ => {}
        }
        let position = if op == "teleport" {
            let coord = |key: &str| {
                args[key]
                    .as_f64()
                    .filter(|v| v.is_finite() && v.abs() <= 30_000_000.0)
                    .map(|v| v as f32)
                    .ok_or_else(invalid)
            };
            Some(Vec3::new(coord("x")?, coord("y")?, coord("z")?))
        } else {
            None
        };
        let name = request["player"]
            .as_str()
            .filter(|s| !s.is_empty())
            .ok_or_else(invalid)?;
        let mut query =
            world.query_filtered::<(ActorView, &PlayerIdentity, &Health), With<Player>>();
        let found = query
            .iter(world)
            .find(|(_, id, _)| id.name().eq_ignore_ascii_case(name))
            .map(|(actor, id, health)| {
                (
                    actor.entity,
                    id.name().to_owned(),
                    actor.feet(),
                    health.current(),
                    health.is_dead(),
                )
            });
        if op == "isOnline" {
            return Ok(json!(found.is_some()));
        }
        let (entity, name, feet, health, dead) =
            found.ok_or(Failure("invalid_argument", "Player is not online"))?;
        match op {
            "isAlive" => Ok(json!(!dead)),
            "position" => Ok(json!({"x": feet.x, "y": feet.y, "z": feet.z})),
            "state" => Ok(
                json!({"name": name, "online": true, "alive": !dead, "health": health,
                "position": {"x": feet.x, "y": feet.y, "z": feet.z}}),
            ),
            "teleport" => {
                world
                    .commands()
                    .entity(entity)
                    .teleport(Teleport::to(position.ok_or_else(invalid)?));
                world.flush();
                Ok(json!({"success": true}))
            }
            _ => Err(Failure("unsupported_action", "Unsupported adapter action")),
        }
    }
}

impl Drop for Agent {
    fn drop(&mut self) {
        let _ = fs::remove_file(self.root.join("ready.json"));
        let _ = fs::remove_file(self.root.join("agent.lock"));
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use chorus::prelude::Transform;

    fn request(
        app: &mut App,
        root: &Path,
        boot: &str,
        op: &str,
        player: &str,
        args: Value,
        cancel: bool,
    ) -> Value {
        let id = Uuid::new_v4().to_string();
        let msg = json!({"schema": ADAPTER_SCHEMA, "adapter_id": ID, "boot": boot,
            "transport_id": id, "deadline_unix_ms": (SystemTime::now() + Duration::from_secs(30))
                .duration_since(UNIX_EPOCH).unwrap().as_millis() as u64,
            "request": {"id": id, "op": op, "player": player, "args": args}});
        if cancel {
            fs::write(
                root.join("requests").join(format!("{id}.cancel")),
                b"cancelled",
            )
            .unwrap();
        }
        publish(
            &root.join("requests").join(format!("{id}.json")),
            &serde_json::to_vec(&msg).unwrap(),
        )
        .unwrap();
        app.world_mut().resource_mut::<Agent>().next_poll = Instant::now();
        app.update();
        serde_json::from_slice(
            &bounded_read(&root.join("responses").join(format!("{id}.json"))).unwrap(),
        )
        .unwrap()
    }

    #[test]
    fn chorus_world_and_mailbox_conform() {
        let root = std::env::temp_dir().join(format!("golem-chorus-{}", Uuid::new_v4()));
        let mut app = App::new();
        app.add_message::<PlayerConnectionChanged>()
            .add_message::<PlayerChatted>()
            .add_plugins(GolemAgentPlugin::new(&root));
        app.update();
        let ready: Value =
            serde_json::from_slice(&bounded_read(&root.join("ready.json")).unwrap()).unwrap();
        let boot = ready["boot"].as_str().unwrap();
        assert_eq!(ready["adapter"]["server"]["version"], VERSION);
        let entity = app
            .world_mut()
            .spawn((
                Player,
                PlayerIdentity::new("Steve".into(), "1".into(), None),
                Transform::at(Vec3::new(1.0, 65.62, 3.0)),
                Health::default(),
            ))
            .id();
        let result = request(&mut app, &root, boot, "list", "", json!({}), false);
        assert_eq!(result["result"], json!(["Steve"]));
        let result = request(
            &mut app,
            &root,
            boot,
            "teleport",
            "Steve",
            json!({"x": 4, "y": 70, "z": 6}),
            false,
        );
        assert_eq!(result["ok"], true);
        let position = request(&mut app, &root, boot, "position", "Steve", json!({}), false);
        assert_eq!(position["result"]["x"].as_f64(), Some(4.0));
        assert!((position["result"]["y"].as_f64().unwrap() - 70.0).abs() < 0.01);
        let result = request(
            &mut app,
            &root,
            boot,
            "teleport",
            "Steve",
            json!({"x": "bad", "y": 1, "z": 2}),
            false,
        );
        assert_eq!(result["failure"]["code"], "invalid_argument");
        let result = request(&mut app, &root, "old-boot", "list", "", json!({}), false);
        assert_eq!(result["failure"]["code"], "identity_mismatch");
        let result = request(&mut app, &root, boot, "list", "", json!({}), true);
        assert_eq!(result["failure"]["code"], "cancelled");
        let result = request(&mut app, &root, boot, "spawn", "Steve", json!({}), false);
        assert_eq!(result["failure"]["code"], "unsupported_action");
        request(
            &mut app,
            &root,
            boot,
            "subscribe",
            "",
            json!({"class": "PlayerJoinEvent"}),
            false,
        );
        app.world_mut()
            .write_message(PlayerConnectionChanged::Joined {
                entity,
                name: "Steve".into(),
            });
        app.update();
        let result = request(&mut app, &root, boot, "events", "", json!({}), false);
        assert_eq!(result["result"]["events"][0]["class"], "PlayerJoinEvent");
        let journal = fs::read_to_string(root.join(format!("journal-{boot}.jsonl"))).unwrap();
        for (index, line) in journal.lines().enumerate() {
            let row: Value = serde_json::from_str(line).unwrap();
            assert_eq!(row["sequence"], index + 1);
        }
        drop(app);
        assert!(!root.join("ready.json").exists());
        assert!(!root.join("agent.lock").exists());
        fs::remove_dir_all(root).unwrap();
    }
}
