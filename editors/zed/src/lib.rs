mod pin;

use std::fs::{self, File};
use std::io::{self, Read};
use std::path::Path;

use sha2::{Digest, Sha256};
use zed_extension_api::{
    self as zed, Architecture, DownloadedFileType, LanguageServerId,
    LanguageServerInstallationStatus, Os, Result, Worktree,
};

const RELEASES: &str = "https://github.com/orbit-online/agent-memos/releases/download";
const NO_PIN: &str = "this build of the agent-memos extension pins no memo release: \
    take the extension from the branch stable of orbit-online/agent-memos";

#[derive(Debug, PartialEq)]
enum Archive {
    TarGz,
    Zip,
}

#[derive(Debug, PartialEq)]
struct Asset {
    name: String,
    archive: Archive,
    member: &'static str,
}

fn asset(version: &str, os: Os, arch: Architecture) -> Result<Asset> {
    let arch = match arch {
        Architecture::X8664 => "amd64",
        Architecture::Aarch64 => "arm64",
        Architecture::X86 => return Err("memo has no release for 32-bit x86".into()),
    };
    let (os, archive, ext, member) = match os {
        Os::Linux => ("linux", Archive::TarGz, "tar.gz", "memo"),
        Os::Mac => ("darwin", Archive::TarGz, "tar.gz", "memo"),
        Os::Windows => ("windows", Archive::Zip, "zip", "memo.exe"),
    };
    Ok(Asset {
        name: format!("agent-memos_{version}_{os}_{arch}.{ext}"),
        archive,
        member,
    })
}

fn binary_name(version: &str, os: Os) -> String {
    match os {
        Os::Windows => format!("memo-{version}.exe"),
        _ => format!("memo-{version}"),
    }
}

fn checksum<'a>(checksums: &'a str, file: &str) -> Option<&'a str> {
    checksums.lines().find_map(|line| {
        let (sum, name) = line.split_once("  ")?;
        (name == file).then_some(sum)
    })
}

fn sha256_hex(mut reader: impl Read) -> io::Result<String> {
    let mut hasher = Sha256::new();
    let mut buf = [0u8; 64 * 1024];
    loop {
        let n = reader.read(&mut buf)?;
        if n == 0 {
            break;
        }
        hasher.update(&buf[..n]);
    }
    Ok(hasher
        .finalize()
        .iter()
        .map(|b| format!("{b:02x}"))
        .collect())
}

fn verify(path: &Path, expected: &str) -> Result<()> {
    let file = File::open(path).map_err(|e| format!("open {}: {e}", path.display()))?;
    let actual = sha256_hex(file).map_err(|e| format!("read {}: {e}", path.display()))?;
    if actual != expected {
        return Err(format!(
            "{} has the SHA-256 {actual}, the release lists {expected}",
            path.display()
        ));
    }
    Ok(())
}

fn unpack(archive: &Path, kind: &Archive, member: &str, dest: &Path) -> Result<()> {
    let file = File::open(archive).map_err(|e| format!("open {}: {e}", archive.display()))?;
    let unpacked = match kind {
        Archive::TarGz => unpack_tar_gz(file, member, dest),
        Archive::Zip => unpack_zip(file, member, dest),
    };
    unpacked.map_err(|e| format!("unpack {member} from {}: {e}", archive.display()))
}

fn unpack_tar_gz(file: File, member: &str, dest: &Path) -> io::Result<()> {
    let mut tar = tar::Archive::new(flate2::read::GzDecoder::new(file));
    for entry in tar.entries()? {
        let mut entry = entry?;
        if entry.header().entry_type().is_file() && entry.path()? == Path::new(member) {
            io::copy(&mut entry, &mut File::create(dest)?)?;
            return Ok(());
        }
    }
    Err(io::Error::new(io::ErrorKind::NotFound, "no such member"))
}

fn unpack_zip(file: File, member: &str, dest: &Path) -> io::Result<()> {
    let mut zip = zip::ZipArchive::new(file)?;
    let mut entry = zip.by_name(member)?;
    io::copy(&mut entry, &mut File::create(dest)?)?;
    Ok(())
}

fn remove_other_copies(dir: &Path, keep: &str) -> io::Result<()> {
    for entry in fs::read_dir(dir)? {
        let entry = entry?;
        let name = entry.file_name();
        let Some(name) = name.to_str() else { continue };
        if name.starts_with("memo-") && name != keep && entry.file_type()?.is_file() {
            fs::remove_file(entry.path())?;
        }
    }
    Ok(())
}

fn install(
    version: &str,
    checksums: &str,
    os: Os,
    arch: Architecture,
    downloading: impl FnOnce(),
) -> Result<String> {
    let binary = binary_name(version, os);
    if Path::new(&binary).is_file() {
        return Ok(binary);
    }
    downloading();
    let asset = asset(version, os, arch)?;
    let expected = checksum(checksums, &asset.name)
        .ok_or_else(|| format!("the pinned checksums list no {}", asset.name))?;
    let url = format!("{RELEASES}/v{version}/{}", asset.name);
    zed::download_file(&url, &asset.name, DownloadedFileType::Uncompressed)
        .map_err(|e| format!("download {url}: {e}"))?;
    let archive = Path::new(&asset.name);
    let partial = format!("{binary}.part");
    let unpacked = verify(archive, expected)
        .and_then(|()| unpack(archive, &asset.archive, asset.member, Path::new(&partial)));
    let _ = fs::remove_file(archive);
    if let Err(e) = unpacked {
        let _ = fs::remove_file(&partial);
        return Err(e);
    }
    zed::make_file_executable(&partial)?;
    fs::rename(&partial, &binary).map_err(|e| format!("rename {partial}: {e}"))?;
    remove_other_copies(Path::new("."), &binary)
        .map_err(|e| format!("remove older copies of memo: {e}"))?;
    Ok(binary)
}

struct Memo;

impl zed::Extension for Memo {
    fn new() -> Self {
        Memo
    }

    fn language_server_command(
        &mut self,
        id: &LanguageServerId,
        worktree: &Worktree,
    ) -> Result<zed::Command> {
        if pin::VERSION.is_empty() {
            return Err(NO_PIN.into());
        }
        let (os, arch) = zed::current_platform();
        let downloading = || {
            zed::set_language_server_installation_status(
                id,
                &LanguageServerInstallationStatus::Downloading,
            )
        };
        match install(pin::VERSION, pin::CHECKSUMS, os, arch, downloading) {
            Ok(command) => {
                zed::set_language_server_installation_status(
                    id,
                    &LanguageServerInstallationStatus::None,
                );
                Ok(zed::Command {
                    command,
                    args: vec!["lsp".into()],
                    env: worktree.shell_env(),
                })
            }
            Err(e) => {
                zed::set_language_server_installation_status(
                    id,
                    &LanguageServerInstallationStatus::Failed(e.clone()),
                );
                Err(e)
            }
        }
    }
}

zed::register_extension!(Memo);

#[cfg(test)]
mod tests;
