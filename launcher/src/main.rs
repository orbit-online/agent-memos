use std::ffi::OsString;
use std::fs::{self, File, OpenOptions};
use std::io::{self, BufReader, Read, Seek, SeekFrom, Write};
use std::path::{Path, PathBuf};
use std::process;
use std::sync::{Mutex, OnceLock};
use std::time::{Duration, Instant, SystemTime};

use serde::Deserialize;

#[cfg(windows)]
mod windows;

#[cfg(target_os = "linux")]
const OS: &str = "linux";
#[cfg(target_os = "macos")]
const OS: &str = "macos";
#[cfg(windows)]
const OS: &str = "windows";
#[cfg(target_arch = "x86_64")]
const ARCH: &str = "x86_64";
#[cfg(target_arch = "aarch64")]
const ARCH: &str = "aarch64";

const MANIFEST_SUFFIX: &str = ".manifest.json";
const MAX_PAYLOAD: u64 = 1 << 30;
const MAX_REDIRECTS: usize = 10;
const SWEEP_AGE: Duration = Duration::from_secs(30 * 24 * 3600);

static PREFIX: OnceLock<String> = OnceLock::new();
static TEMPS: Mutex<Vec<PathBuf>> = Mutex::new(Vec::new());

fn die(msg: impl std::fmt::Display) -> ! {
    for t in TEMPS.lock().map(|mut t| std::mem::take(&mut *t)).unwrap_or_default() {
        let _ = fs::remove_file(t);
    }
    note(msg);
    process::exit(1);
}

fn note(msg: impl std::fmt::Display) {
    let prefix = PREFIX.get().map(String::as_str).unwrap_or("launcher");
    let _ = writeln!(io::stderr(), "{prefix}: {}", without_userinfo(&msg.to_string()));
}

/// msg with the user name and password of each URL in it left out.
fn without_userinfo(msg: &str) -> String {
    let mut out = String::new();
    let mut rest = msg;
    while let Some(i) = rest.find("://") {
        out.push_str(&rest[..i + 3]);
        rest = &rest[i + 3..];
        let end = rest.find(|c: char| "/?#".contains(c) || c.is_whitespace()).unwrap_or(rest.len());
        if let Some(at) = rest[..end].rfind('@') {
            rest = &rest[at + 1..];
        }
    }
    out.push_str(rest);
    out
}

/// url without its user name and password. Of a URL that does not parse, as
/// one whose password holds a raw '/', '#', '?', backslash or blank, or one with
/// no "//" or no host after the scheme, all between the colon of the scheme
/// and the last '@' is left out.
fn shown(url: &str) -> String {
    let Some(colon) = url.find(':') else { return url.to_string() };
    let (scheme, rest) = (&url[..colon], &url[colon + 1..]);
    let parsed = rest.strip_prefix("//").filter(|r| {
        let authority = &r[..r.find(['/', '?', '#']).unwrap_or(r.len())];
        let host_port = authority.rsplit('@').next().unwrap_or_default();
        let port_ok = host_port.rsplit_once(':').is_none_or(|(_, p)| p.bytes().all(|b| b.is_ascii_digit()));
        let host_ok = !host_port.is_empty() || scheme.eq_ignore_ascii_case("file") && !authority.contains('@');
        host_ok && port_ok && !url.contains(|c: char| c.is_whitespace() || c == '\\')
    });
    match parsed {
        Some(r) => {
            let authority = &r[..r.find(['/', '?', '#']).unwrap_or(r.len())];
            match authority.rfind('@') {
                Some(a) => format!("{scheme}://{}", &r[a + 1..]),
                None => url.to_string(),
            }
        }
        None => match rest.rfind('@') {
            Some(a) => format!("{scheme}:{}", &rest[a + 1..]),
            None => url.to_string(),
        },
    }
}

#[derive(Clone, Copy, PartialEq, Deserialize)]
enum Format {
    #[serde(rename = "tar.gz")]
    TarGz,
    #[serde(rename = "zip")]
    Zip,
    #[serde(rename = "gz")]
    Gz,
    #[serde(rename = "raw")]
    Raw,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Payload {
    format: Format,
    #[serde(deserialize_with = "sha256")]
    sha256: [u8; 32],
    file: String,
    url: String,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Mirror {
    env: String,
    prefix: String,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Payloads {
    #[serde(rename = "linux-x86_64", default, deserialize_with = "present")]
    linux_x86_64: Option<Payload>,
    #[serde(rename = "linux-aarch64", default, deserialize_with = "present")]
    linux_aarch64: Option<Payload>,
    #[serde(rename = "macos-x86_64", default, deserialize_with = "present")]
    macos_x86_64: Option<Payload>,
    #[serde(rename = "macos-aarch64", default, deserialize_with = "present")]
    macos_aarch64: Option<Payload>,
    #[serde(rename = "windows-x86_64", default, deserialize_with = "present")]
    windows_x86_64: Option<Payload>,
    #[serde(rename = "windows-aarch64", default, deserialize_with = "present")]
    windows_aarch64: Option<Payload>,
}

impl Payloads {
    fn all(&self) -> impl Iterator<Item = (&'static str, &Payload)> {
        [
            ("linux-x86_64", self.linux_x86_64.as_ref()),
            ("linux-aarch64", self.linux_aarch64.as_ref()),
            ("macos-x86_64", self.macos_x86_64.as_ref()),
            ("macos-aarch64", self.macos_aarch64.as_ref()),
            ("windows-x86_64", self.windows_x86_64.as_ref()),
            ("windows-aarch64", self.windows_aarch64.as_ref()),
        ]
        .into_iter()
        .filter_map(|(platform, p)| Some((platform, p?)))
    }
}

// Struct fields rather than maps throughout: serde's derive refuses a field
// name that comes twice, where a map would keep the last value. The derive also
// reads an array in place of an object, by position, which skips the key
// checks; parse_manifest refuses every array before this runs.
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Manifest {
    #[serde(rename = "launcher-manifest")]
    format: u32,
    name: String,
    version: String,
    #[serde(default, deserialize_with = "present")]
    mirror: Option<Mirror>,
    payloads: Payloads,
}

// A key that is there has to hold a value: null is refused, not read as absent.
fn present<'de, D: serde::Deserializer<'de>, T: Deserialize<'de>>(d: D) -> Result<Option<T>, D::Error> {
    T::deserialize(d).map(Some)
}

fn sha256<'de, D: serde::Deserializer<'de>>(d: D) -> Result<[u8; 32], D::Error> {
    let s = String::deserialize(d)?;
    parse_hex(&s).ok_or_else(|| serde::de::Error::custom(format!("\"{s}\" is no SHA-256 in hex")))
}

fn parse_hex(s: &str) -> Option<[u8; 32]> {
    if s.len() != 64 || !s.bytes().all(|b| b.is_ascii_hexdigit()) {
        return None;
    }
    let mut out = [0u8; 32];
    for (i, o) in out.iter_mut().enumerate() {
        *o = u8::from_str_radix(&s[2 * i..2 * i + 2], 16).ok()?;
    }
    Some(out)
}

fn hex(b: &[u8]) -> String {
    b.iter().map(|x| format!("{x:02x}")).collect()
}

fn valid_member(file: &str, nested: bool) -> bool {
    let parts: Vec<&str> = file.split('/').collect();
    !file.contains(['\\', '\0'])
        && (nested || parts.len() == 1)
        && parts.iter().all(|p| !p.is_empty() && *p != "." && *p != "..")
}

fn refuse_arrays(v: &serde_json::Value, key: &str, path: &Path) {
    match v {
        serde_json::Value::Array(_) => {
            let key = if key.is_empty() { "the manifest" } else { key };
            die(format!("{}: {key}: an array, where the manifest has no arrays", path.display()))
        }
        serde_json::Value::Object(o) => {
            for (k, v) in o {
                refuse_arrays(v, &if key.is_empty() { k.clone() } else { format!("{key}.{k}") }, path);
            }
        }
        _ => {}
    }
}

fn parse_manifest(text: &str, path: &Path) -> Manifest {
    let at = path.display();
    let tree: serde_json::Value = serde_json::from_str(text).unwrap_or_else(|e| die(format!("{at}: {e}")));
    refuse_arrays(&tree, "", path);
    let de = &mut serde_json::Deserializer::from_str(text);
    let m: Manifest = serde_path_to_error::deserialize(&mut *de).unwrap_or_else(|e| {
        let key = e.path().to_string();
        if key == "." || e.inner().is_syntax() || e.inner().is_eof() {
            die(format!("{at}: {}", e.inner()))
        }
        die(format!("{at}: {key}: {}", e.inner()))
    });
    de.end().unwrap_or_else(|e| die(format!("{at}: {e}")));
    if m.format != 1 {
        die(format!("{at}: launcher-manifest: this launcher reads version 1, not {}", m.format));
    }
    let version_ok = |c: char| c.is_ascii_alphanumeric() || ".+-".contains(c);
    if m.version.is_empty() || m.version.len() > 32 || m.version.starts_with('.') || !m.version.chars().all(version_ok) {
        die(format!(
            "{at}: version: \"{}\" may hold only 1 to 32 letters, digits, '.', '+' and '-', and may not start with '.'",
            m.version
        ));
    }
    let name_ok = |c: char| c.is_ascii_alphanumeric() || "._-".contains(c);
    let stem = m.name.split('.').next().unwrap_or_default().to_ascii_uppercase();
    let device = matches!(stem.as_str(), "CON" | "PRN" | "AUX" | "NUL")
        || stem.len() == 4 && (stem.starts_with("COM") || stem.starts_with("LPT")) && stem.as_bytes()[3].is_ascii_digit();
    if m.name.is_empty() || m.name.starts_with('.') || m.name.ends_with('.') || device || !m.name.chars().all(name_ok) {
        die(format!(
            "{at}: name: \"{}\" may hold only letters, digits, '.', '_' and '-', may not start or end with '.', and may not name a device of Windows (CON, PRN, AUX, NUL, COM0 to COM9, LPT0 to LPT9, with or without an extension)",
            m.name
        ));
    }
    if m.payloads.all().next().is_none() {
        die(format!("{at}: payloads: names no platform"));
    }
    for (platform, p) in m.payloads.all() {
        if !valid_member(&p.file, matches!(p.format, Format::TarGz | Format::Zip)) {
            die(format!("{at}: payloads.{platform}.file: \"{}\" is no file name for this format", p.file));
        }
    }
    m
}

fn platform() -> String {
    #[cfg(windows)]
    return windows::native_platform();
    #[cfg(not(windows))]
    format!("{OS}-{ARCH}")
}

fn absolute_env(name: &str) -> Option<PathBuf> {
    env::var_os(name).map(PathBuf::from).filter(|p| p.is_absolute())
}

use std::env;

fn data_dir(bin_dir: &Path, name: &str) -> PathBuf {
    let up = |p: &Path| p.parent().map(Path::to_path_buf);
    if let Some(cache) = up(bin_dir).and_then(|root| up(&root)).and_then(|pd| up(&pd)).and_then(|md| up(&md)) {
        let plugin_dir = up(bin_dir).and_then(|r| up(&r)).unwrap();
        let marketplace_dir = up(&plugin_dir).unwrap();
        if cache.file_name().is_some_and(|n| n == "cache") {
            let plugins = up(&cache).unwrap_or_default();
            if plugins.join("known_marketplaces.json").exists() {
                let id: String = format!(
                    "{}@{}",
                    plugin_dir.file_name().unwrap_or_default().to_string_lossy(),
                    marketplace_dir.file_name().unwrap_or_default().to_string_lossy()
                )
                .chars()
                .map(|c| if c.is_ascii_alphanumeric() || c == '_' || c == '-' { c } else { '-' })
                .collect();
                return plugins.join("data").join(id);
            }
        }
    }
    if let Some(d) = absolute_env("CLAUDE_PLUGIN_DATA") {
        return d;
    }
    if cfg!(windows) {
        return absolute_env("LOCALAPPDATA")
            .map(|d| d.join(name))
            .unwrap_or_else(|| die("LOCALAPPDATA is not an absolute path, so there is no place for the payload"));
    }
    if let Some(d) = absolute_env("XDG_CACHE_HOME") {
        return d.join(name);
    }
    absolute_env("HOME")
        .map(|d| d.join(".cache").join(name))
        .unwrap_or_else(|| die("HOME is not an absolute path, so there is no place for the payload"))
}

/// Creates path and its missing parents with mode 0700, whatever the umask.
/// A directory that exists keeps its mode.
fn make_dir(path: &Path) {
    if path.is_dir() {
        return;
    }
    if let Some(parent) = path.parent().filter(|p| !p.as_os_str().is_empty()) {
        make_dir(parent);
    }
    #[cfg(unix)]
    let b = {
        let mut b = fs::DirBuilder::new();
        std::os::unix::fs::DirBuilderExt::mode(&mut b, 0o700);
        b
    };
    #[cfg(not(unix))]
    let b = fs::DirBuilder::new();
    match b.create(path) {
        Ok(()) => {
            #[cfg(unix)]
            {
                use std::os::unix::fs::PermissionsExt;
                fs::set_permissions(path, fs::Permissions::from_mode(0o700))
                    .unwrap_or_else(|e| die(format!("cannot make {} private: {e}", path.display())));
            }
        }
        Err(e) if e.kind() == io::ErrorKind::AlreadyExists && path.is_dir() => {}
        Err(e) => die(format!("cannot make {}: {e}", path.display())),
    }
}

fn unique() -> String {
    let nanos = SystemTime::now().duration_since(SystemTime::UNIX_EPOCH).map(|d| d.as_nanos()).unwrap_or(0);
    format!("{}-{nanos}", process::id())
}

/// A temp beside target, named after it so that the sweep removes it once it
/// is old.
fn temp_for(target: &Path, mode: u32) -> (PathBuf, File) {
    let mut name = target.as_os_str().to_owned();
    name.push(format!(".part-{}", unique()));
    let path = PathBuf::from(name);
    let mut o = OpenOptions::new();
    o.read(true).write(true).create_new(true);
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut o, mode);
    #[cfg(not(unix))]
    let _ = mode;
    let f = o.open(&path).unwrap_or_else(|e| die(format!("cannot make {}: {e}", path.display())));
    TEMPS.lock().unwrap().push(path.clone());
    (path, f)
}

fn forget_temp(path: &Path) {
    TEMPS.lock().unwrap().retain(|t| t != path);
}

/// The name of the copy of p: the payload file with the version and the
/// first 8 hex digits of the pinned SHA-256, as memo_0.4.6_3f2a1b9c.
fn copy_name(m: &Manifest, p: &Payload) -> (String, String) {
    let file = p.file.rsplit('/').next().unwrap();
    let ext = if cfg!(windows) { ".exe" } else { "" };
    let stem = if cfg!(windows) && file.to_ascii_lowercase().ends_with(".exe") { &file[..file.len() - 4] } else { file };
    (format!("{stem}_"), format!("{stem}_{}_{}{ext}", m.version, &hex(&p.sha256)[..8]))
}

/// Sets the modification time of the copy to now, which keeps it from the
/// sweep of launchers of other versions.
fn touch(target: &Path) {
    let mut o = OpenOptions::new();
    #[cfg(windows)]
    std::os::windows::fs::OpenOptionsExt::access_mode(&mut o, 0x0100);
    #[cfg(not(windows))]
    o.read(true);
    if let Ok(f) = o.open(target) {
        let _ = f.set_modified(SystemTime::now());
    }
}

/// Removes the files in dir whose name starts with prefix, other than keep,
/// that no start has touched for SWEEP_AGE; a copy that runs on Windows stays
/// for a later start.
fn sweep(dir: &Path, prefix: &str, keep: &str) {
    let Ok(entries) = fs::read_dir(dir) else { return };
    for e in entries.flatten() {
        let name = e.file_name();
        let name = name.to_string_lossy();
        if !name.starts_with(prefix) || name == keep || !e.file_type().is_ok_and(|t| t.is_file()) {
            continue;
        }
        if e.metadata().and_then(|m| m.modified()).ok().and_then(|t| t.elapsed().ok()).is_some_and(|a| a > SWEEP_AGE) {
            let _ = fs::remove_file(e.path());
        }
    }
}

fn main() {
    // ureq takes the TLS provider that the process installed.
    let _ = rustls::crypto::aws_lc_rs::default_provider().install_default();
    let exe = env::current_exe().unwrap_or_else(|e| die(format!("cannot find its own path: {e}")));
    let dir = exe.parent().unwrap_or_else(|| die("cannot find its own directory")).to_path_buf();
    let base = exe.file_name().unwrap_or_default().to_string_lossy().into_owned();
    let stem = base.split('.').next().unwrap_or_default().to_string();
    let manifest_path = dir.join(format!("{stem}{MANIFEST_SUFFIX}"));
    let mut text = String::new();
    File::open(&manifest_path)
        .and_then(|f| f.take(1 << 20).read_to_string(&mut text))
        .unwrap_or_else(|e| die(format!("cannot read {}: {e}", manifest_path.display())));
    let m = parse_manifest(&text, &manifest_path);
    let _ = PREFIX.set(m.name.clone());
    let want = platform();
    let (_, p) = m
        .payloads
        .all()
        .find(|(platform, _)| *platform == want)
        .unwrap_or_else(|| die(format!("{} has no payload for {want}", manifest_path.display())));

    let data = data_dir(&dir, &m.name);
    let (prefix, copy) = copy_name(&m, p);
    let target = data.join(&copy);
    if !target.is_file() {
        install(&m, p, &data, &target);
    }
    touch(&target);
    sweep(&data, &prefix, &copy);
    run(&target, env::args_os().skip(1).collect());
}

#[cfg(unix)]
fn run(target: &Path, args: Vec<OsString>) -> ! {
    use std::ffi::CString;
    use std::os::unix::ffi::OsStrExt;
    let c = |s: &std::ffi::OsStr| CString::new(s.as_bytes()).unwrap_or_else(|_| die("an argument holds a NUL byte"));
    let argv: Vec<CString> = std::iter::once(c(target.as_os_str())).chain(args.iter().map(|a| c(a))).collect();
    let argp: Vec<*const libc::c_char> = argv.iter().map(|s| s.as_ptr()).chain([std::ptr::null()]).collect();
    // Rust starts with SIGPIPE ignored, which an exec would hand on.
    unsafe { libc::signal(libc::SIGPIPE, libc::SIG_DFL) };
    unsafe { libc::execv(argv[0].as_ptr(), argp.as_ptr()) };
    die(format!("cannot run {}: {}", target.display(), io::Error::last_os_error()))
}

#[cfg(windows)]
fn run(target: &Path, args: Vec<OsString>) -> ! {
    let e = windows::run_and_exit(target, args);
    die(format!("cannot run {}: {e}", target.display()))
}

fn install(m: &Manifest, p: &Payload, data: &Path, target: &Path) {
    make_dir(data);
    let mut url = p.url.clone();
    if let Some(Mirror { env: var, prefix }) = &m.mirror {
        if let Some(mirror) = env::var(var).ok().filter(|v| !v.is_empty()) {
            let prefix = prefix.trim_end_matches('/');
            if let Some(rest) = url.strip_prefix(prefix) {
                url = format!("{}{rest}", mirror.trim_end_matches('/'));
            }
        }
    }

    let (dl_path, mut dl) = temp_for(target, 0o600);
    let shown = shown(&url);
    note(format!("fetching {shown}"));
    let got = fetch(&url, &mut dl).unwrap_or_else(|e| die(format!("could not fetch {shown}: {e}")));
    if got != p.sha256 {
        die(format!(
            "the SHA-256 of {shown} is {}, but the manifest pins {}; refusing to run it",
            hex(&got),
            hex(&p.sha256)
        ));
    }

    let (tmp_path, mut tmp) = temp_for(target, 0o700);
    dl.seek(SeekFrom::Start(0)).unwrap_or_else(|e| die(format!("cannot read {}: {e}", dl_path.display())));
    unpack(p, dl, &mut tmp).unwrap_or_else(|e| die(format!("cannot unpack {} from {shown}: {e}", p.file)));
    tmp.sync_all().unwrap_or_else(|e| die(format!("cannot write {}: {e}", tmp_path.display())));
    drop(tmp);
    let _ = fs::remove_file(&dl_path);
    forget_temp(&dl_path);
    // Another launcher of the same version may have put the same copy there.
    if let Err(e) = fs::rename(&tmp_path, target) {
        let _ = fs::remove_file(&tmp_path);
        if !target.is_file() {
            die(format!("cannot put {}: {e}", target.display()));
        }
    }
    forget_temp(&tmp_path);
}

fn unpack(p: &Payload, archive: File, out: &mut File) -> io::Result<()> {
    let bad = |msg: String| io::Error::new(io::ErrorKind::InvalidData, msg);
    match p.format {
        Format::Raw => io::copy(&mut BufReader::new(archive), out),
        Format::Gz => io::copy(&mut flate2::read::GzDecoder::new(BufReader::new(archive)), out),
        Format::TarGz => {
            let mut tar = tar::Archive::new(flate2::read::GzDecoder::new(BufReader::new(archive)));
            for entry in tar.entries()? {
                let mut entry = entry?;
                let path = entry.path_bytes();
                let name = path.strip_prefix(b"./").unwrap_or(&path);
                if name == p.file.as_bytes() && entry.header().entry_type().is_file() {
                    return io::copy(&mut entry, out).map(drop);
                }
            }
            Err(bad(format!("the archive holds no file {}", p.file)))
        }
        Format::Zip => {
            let mut zip = zip::ZipArchive::new(BufReader::new(archive)).map_err(|e| bad(e.to_string()))?;
            let mut entry = zip.by_name(&p.file).map_err(|e| bad(format!("{}: {e}", p.file)))?;
            if !entry.is_file() {
                return Err(bad(format!("{} is no file in the archive", p.file)));
            }
            io::copy(&mut entry, out)
        }
    }
    .map(drop)
}

fn fetch(url: &str, out: &mut File) -> Result<[u8; 32], String> {
    let mut ctx = aws_lc_rs::digest::Context::new(&aws_lc_rs::digest::SHA256);
    let mut copy = |r: &mut dyn Read, expected: Option<u64>| -> Result<(), String> {
        let mut buf = vec![0u8; 64 * 1024];
        let mut total: u64 = 0;
        loop {
            let n = match r.read(&mut buf) {
                Ok(0) => break,
                Ok(n) => n,
                Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
                Err(e) => return Err(format!("the download broke off after {total} bytes: {}", reason(&e))),
            };
            total += n as u64;
            ctx.update(&buf[..n]);
            out.write_all(&buf[..n]).map_err(|e| format!("cannot write the download: {e}"))?;
        }
        if let Some(len) = expected.filter(|l| *l != total) {
            return Err(format!("the download ended after {total} of {len} bytes"));
        }
        Ok(())
    };

    if let Some(rest) = url.get(..7).filter(|s| s.eq_ignore_ascii_case("file://")).map(|_| &url[7..]) {
        let (host, path) = rest.split_at(rest.find('/').unwrap_or(rest.len()));
        if !host.is_empty() && !host.eq_ignore_ascii_case("localhost") {
            return Err("a file:// URL may name no host but localhost".into());
        }
        let path = if cfg!(windows) { path.strip_prefix('/').filter(|p| p.get(1..2) == Some(":")).unwrap_or(path) } else { path };
        let mut o = OpenOptions::new();
        o.read(true);
        #[cfg(unix)]
        std::os::unix::fs::OpenOptionsExt::custom_flags(&mut o, libc::O_NONBLOCK);
        let f = o.open(path).map_err(|e| format!("{path}: {e}"))?;
        let meta = f.metadata().map_err(|e| format!("{path}: {e}"))?;
        if !meta.is_file() {
            return Err(format!("{path} is no regular file"));
        }
        if meta.len() > MAX_PAYLOAD {
            return Err(format!("{path} is larger than {MAX_PAYLOAD} bytes"));
        }
        copy(&mut f.take(MAX_PAYLOAD), Some(meta.len()))?;
    } else {
        let deadline = Instant::now() + Duration::from_secs(15 * 60);
        let https = url.get(..8).is_some_and(|s| s.eq_ignore_ascii_case("https://"));
        let mut url = url.to_string();
        let mut redirects = 0;
        let mut res = loop {
            let left = deadline.saturating_duration_since(Instant::now());
            if left.is_zero() {
                return Err("no answer in time (global)".into());
            }
            let res = agent(proxy_for(&url)?, https, left).get(&url).call().map_err(|e| describe(&e))?;
            if !res.status().is_redirection() {
                break res;
            }
            let to = res.headers().get("location").and_then(|v| v.to_str().ok()).ok_or_else(|| {
                format!("the server answered {} without a Location to follow", res.status().as_u16())
            })?;
            let next = resolve(&url, to);
            let is = |scheme: &str| next.get(..scheme.len()).is_some_and(|s| s.eq_ignore_ascii_case(scheme));
            if https && is("http://") {
                return Err(format!("refusing to leave https for {}", shown(&next)));
            }
            if !is("https://") && !(!https && is("http://")) {
                let allowed = if https { "https" } else { "http or https" };
                return Err(format!("the server redirected to {}, which is no {allowed} URL; refusing to follow", shown(&next)));
            }
            redirects += 1;
            if redirects > MAX_REDIRECTS {
                return Err(format!("more than {MAX_REDIRECTS} redirects"));
            }
            url = next;
        };
        let expected = res.body().content_length();
        let mut body = res.body_mut().with_config().limit(MAX_PAYLOAD).reader();
        copy(&mut body, expected)?;
    }
    let mut sum = [0u8; 32];
    sum.copy_from_slice(ctx.finish().as_ref());
    Ok(sum)
}

/// An agent for one request: redirects come back as responses, so that
/// fetch decides about each one.
fn agent(proxy: Option<ureq::Proxy>, https: bool, left: Duration) -> ureq::Agent {
    let tls = ureq::tls::TlsConfig::builder()
        .root_certs(ureq::tls::RootCerts::PlatformVerifier)
        .build();
    ureq::Agent::config_builder()
        .tls_config(tls)
        .https_only(https)
        .proxy(proxy)
        .max_redirects(0)
        .timeout_resolve(Some(Duration::from_secs(30)))
        .timeout_connect(Some(Duration::from_secs(30)))
        .timeout_per_read(Some(Duration::from_secs(30)))
        .timeout_per_write(Some(Duration::from_secs(30)))
        .timeout_global(Some(left))
        .user_agent("launcher")
        .build()
        .into()
}

// The proxy for one request, chosen from the environment the way curl chooses
// it, in place of ureq's own reading (Proxy::try_from_env). It is the one
// place where the launcher reads proxy variables; dropping proxy_for and
// no_proxy_matches and passing Proxy::try_from_env() to agent restores ureq's
// rules.
fn proxy_for(url: &str) -> Result<Option<ureq::Proxy>, String> {
    let var = |name: &'static str| env::var(name).ok().filter(|v| !v.is_empty()).map(|v| (name, v));
    let names: &[&'static str] = if url.get(..8).is_some_and(|s| s.eq_ignore_ascii_case("https://")) {
        &["https_proxy", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"]
    } else {
        &["http_proxy", "all_proxy", "ALL_PROXY"]
    };
    let Some((name, mut value)) = names.iter().find_map(|n| var(n)) else { return Ok(None) };
    // ureq reads socks:// as SOCKS5, curl as SOCKS4.
    if let Some(rest) = value.get(..8).filter(|s| s.eq_ignore_ascii_case("socks://")).map(|_| value[8..].to_string()) {
        value = format!("socks4://{rest}");
    }
    let proxy = ureq::Proxy::new(&value).map_err(|e| format!("{name} holds no proxy URL that can be used: {e}"))?;
    let host = url.parse::<ureq::http::Uri>().ok().and_then(|u| u.host().map(str::to_string)).unwrap_or_default();
    let no_proxy = var("no_proxy").or_else(|| var("NO_PROXY")).map(|(_, v)| v).unwrap_or_default();
    Ok(if no_proxy_matches(host.trim_start_matches('[').trim_end_matches(']'), &no_proxy) { None } else { Some(proxy) })
}

/// Whether no_proxy exempts host, by curl's rules: "*" alone exempts all;
/// entries are separated by commas with blanks around them; a name matches
/// itself and its subdomains, with a leading or trailing dot ignored; for an IP
/// address host, entries are addresses or CIDR blocks; ports are not compared.
fn no_proxy_matches(host: &str, list: &str) -> bool {
    use std::net::IpAddr;
    if host.is_empty() {
        return false;
    }
    if list == "*" {
        return true;
    }
    let ip = host.parse::<IpAddr>().ok();
    let name = host.strip_suffix('.').unwrap_or(host);
    let blank = [' ', '\t'];
    let mut rest = list;
    loop {
        rest = rest.trim_start_matches(blank);
        let end = rest.find([' ', '\t', ',']).unwrap_or(rest.len());
        let entry = &rest[..end];
        let hit = match ip {
            _ if entry.is_empty() => false,
            Some(ip) => ip_in(ip, entry),
            None => {
                let e = entry.strip_suffix('.').unwrap_or(entry);
                let e = e.strip_prefix('.').unwrap_or(e);
                !e.is_empty()
                    && (name.eq_ignore_ascii_case(e)
                        || name.len() > e.len()
                            && name[name.len() - e.len()..].eq_ignore_ascii_case(e)
                            && name.as_bytes()[name.len() - e.len() - 1] == b'.')
            }
        };
        if hit {
            return true;
        }
        rest = rest[end..].trim_start_matches(blank);
        if !rest.starts_with(',') {
            return false;
        }
        rest = rest.trim_start_matches(',');
    }
}

fn ip_in(ip: std::net::IpAddr, entry: &str) -> bool {
    use std::net::IpAddr;
    let (net, bits) = match entry.split_once('/') {
        Some((n, b)) => match b.parse::<u32>() {
            Ok(b) => (n, Some(b)),
            Err(_) => return false,
        },
        None => (entry, None),
    };
    let masked = |a: u128, b: u128, width: u32, bits: u32| bits <= width && (bits == 0 || (a ^ b) >> (width - bits) == 0);
    match (ip, net.parse::<IpAddr>()) {
        (IpAddr::V4(a), Ok(IpAddr::V4(n))) => masked(u32::from(a).into(), u32::from(n).into(), 32, bits.unwrap_or(32)),
        (IpAddr::V6(a), Ok(IpAddr::V6(n))) => masked(u128::from(a), u128::from(n), 128, bits.unwrap_or(128)),
        _ => false,
    }
}

/// The URL a Location header points to, resolved against the URL that sent it
/// by RFC 3986, section 5.2, without the fragment.
fn resolve(base: &str, to: &str) -> String {
    let (bs, ba, bp, bq) = parts(base);
    let (rs, ra, rp, rq) = parts(to);
    let (s, a, p, q) = if rs.is_some() {
        (rs, ra, remove_dots(rp), rq)
    } else if ra.is_some() {
        (bs, ra, remove_dots(rp), rq)
    } else if rp.is_empty() {
        (bs, ba, bp.to_string(), rq.or(bq))
    } else if rp.starts_with('/') {
        (bs, ba, remove_dots(rp), rq)
    } else {
        let dir = if ba.is_some() && bp.is_empty() { "/" } else { bp.rfind('/').map_or("", |i| &bp[..=i]) };
        (bs, ba, remove_dots(&format!("{dir}{rp}")), rq)
    };
    let mut url = format!("{}:", s.unwrap_or("https"));
    if let Some(a) = a {
        url += &format!("//{a}");
    }
    url += &p;
    if let Some(q) = q {
        url += &format!("?{q}");
    }
    url
}

/// Scheme, authority, path and query of a URI reference.
fn parts(r: &str) -> (Option<&str>, Option<&str>, &str, Option<&str>) {
    let r = r.split('#').next().unwrap_or_default();
    let (scheme, r) = match r.find(':') {
        Some(i) if r.as_bytes()[0].is_ascii_alphabetic() && r[..i].bytes().all(|b| b.is_ascii_alphanumeric() || b"+-.".contains(&b)) => {
            (Some(&r[..i]), &r[i + 1..])
        }
        _ => (None, r),
    };
    let (authority, r) = match r.strip_prefix("//") {
        Some(a) => {
            let end = a.find(['/', '?']).unwrap_or(a.len());
            (Some(&a[..end]), &a[end..])
        }
        None => (None, r),
    };
    let (path, query) = match r.split_once('?') {
        Some((p, q)) => (p, Some(q)),
        None => (r, None),
    };
    (scheme, authority, path, query)
}

/// RFC 3986, section 5.2.4.
fn remove_dots(path: &str) -> String {
    let mut input = path.to_string();
    let mut out = String::new();
    let up = |out: &mut String| out.truncate(out.rfind('/').unwrap_or(0));
    while !input.is_empty() {
        if input.starts_with("../") {
            input.drain(..3);
        } else if input.starts_with("./") || input.starts_with("/./") {
            input.drain(..2);
        } else if input == "/." {
            input = "/".into();
        } else if input.starts_with("/../") {
            input.drain(..3);
            up(&mut out);
        } else if input == "/.." {
            input = "/".into();
            up(&mut out);
        } else if input == "." || input == ".." {
            input.clear();
        } else {
            let start = usize::from(input.starts_with('/'));
            let end = input[start..].find('/').map_or(input.len(), |i| i + start);
            out.extend(input.drain(..end));
        }
    }
    out
}

fn reason(e: &io::Error) -> String {
    match e.get_ref().and_then(|i| i.downcast_ref::<ureq::Error>()) {
        Some(u) => describe(u),
        None => e.to_string(),
    }
}

fn describe(e: &ureq::Error) -> String {
    use ureq::Error as E;
    let text = e.to_string();
    match e {
        E::Timeout(t) => format!("no answer in time ({t})"),
        E::StatusCode(c) => format!("the server answered {c}"),
        E::RequireHttpsOnly(u) => format!("refusing to leave https for {u}"),
        E::Io(i) => reason(i),
        _ if text.contains("No CA certificates were loaded") => {
            "found no root certificates on this system; set SSL_CERT_FILE to a PEM bundle or SSL_CERT_DIR to a directory of them".into()
        }
        _ => text,
    }
}
