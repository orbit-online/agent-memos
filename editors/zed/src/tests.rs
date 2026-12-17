use super::*;
use std::io::Write;

const CHECKSUMS: &str = "\
9a5fbe358e4a239acab8c53f6e59394bd2158bf2baa736b78fc0508630ced969  agent-memos_0.4.7_linux_amd64.tar.gz
31622d313c01c794033646fa9be54e0a69b6867990861bbbee0cb3842a3302d1  agent-memos_0.4.7_windows_amd64.zip
2124965863b39395a40b14bb8ca164874940cea7686ea294256dd1d1035c214a  linux.x64.memo.tar.gz
";

fn scratch(name: &str) -> std::path::PathBuf {
    let dir = std::env::temp_dir().join(format!("zed-agent-memos-{}-{name}", std::process::id()));
    let _ = fs::remove_dir_all(&dir);
    fs::create_dir_all(&dir).unwrap();
    dir
}

#[test]
fn asset_per_platform() {
    let cases = [
        (
            Os::Linux,
            Architecture::X8664,
            "agent-memos_0.4.7_linux_amd64.tar.gz",
            Archive::TarGz,
            "memo",
        ),
        (
            Os::Linux,
            Architecture::Aarch64,
            "agent-memos_0.4.7_linux_arm64.tar.gz",
            Archive::TarGz,
            "memo",
        ),
        (
            Os::Mac,
            Architecture::X8664,
            "agent-memos_0.4.7_darwin_amd64.tar.gz",
            Archive::TarGz,
            "memo",
        ),
        (
            Os::Mac,
            Architecture::Aarch64,
            "agent-memos_0.4.7_darwin_arm64.tar.gz",
            Archive::TarGz,
            "memo",
        ),
        (
            Os::Windows,
            Architecture::X8664,
            "agent-memos_0.4.7_windows_amd64.zip",
            Archive::Zip,
            "memo.exe",
        ),
        (
            Os::Windows,
            Architecture::Aarch64,
            "agent-memos_0.4.7_windows_arm64.zip",
            Archive::Zip,
            "memo.exe",
        ),
    ];
    for (os, arch, name, archive, member) in cases {
        let want = Asset {
            name: name.into(),
            archive,
            member,
        };
        assert_eq!(asset("0.4.7", os, arch), Ok(want));
    }
    assert!(asset("0.4.7", Os::Linux, Architecture::X86).is_err());
}

#[test]
fn binary_names() {
    assert_eq!(binary_name("0.4.7", Os::Linux), "memo-0.4.7");
    assert_eq!(binary_name("0.4.7", Os::Mac), "memo-0.4.7");
    assert_eq!(binary_name("0.4.7", Os::Windows), "memo-0.4.7.exe");
}

#[test]
fn checksum_of_an_asset() {
    assert_eq!(
        checksum(CHECKSUMS, "agent-memos_0.4.7_windows_amd64.zip"),
        Some("31622d313c01c794033646fa9be54e0a69b6867990861bbbee0cb3842a3302d1")
    );
    assert_eq!(
        checksum(CHECKSUMS, "agent-memos_0.4.7_linux_arm64.tar.gz"),
        None
    );
    assert_eq!(checksum(CHECKSUMS, "linux_amd64.tar.gz"), None);
    assert_eq!(checksum("", "agent-memos_0.4.7_linux_amd64.tar.gz"), None);
}

#[test]
fn sha256_of_abc() {
    assert_eq!(
        sha256_hex(&b"abc"[..]).unwrap(),
        "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
    );
}

#[test]
fn verify_compares_the_checksum() {
    let dir = scratch("verify");
    let file = dir.join("archive");
    fs::write(&file, b"abc").unwrap();
    assert!(verify(
        &file,
        "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
    )
    .is_ok());
    assert!(verify(
        &file,
        "0000000000000000000000000000000000000000000000000000000000000000"
    )
    .is_err());
}

fn tar_gz(path: &Path, members: &[(&str, &[u8])]) {
    let gz =
        flate2::write::GzEncoder::new(File::create(path).unwrap(), flate2::Compression::default());
    let mut tar = tar::Builder::new(gz);
    for (name, data) in members {
        let mut header = tar::Header::new_gnu();
        header.set_size(data.len() as u64);
        header.set_mode(0o755);
        header.set_cksum();
        tar.append_data(&mut header, name, *data).unwrap();
    }
    tar.into_inner().unwrap().finish().unwrap();
}

fn zip(path: &Path, members: &[(&str, &[u8])]) {
    let mut zip = zip::ZipWriter::new(File::create(path).unwrap());
    let options = zip::write::SimpleFileOptions::default()
        .compression_method(zip::CompressionMethod::Deflated);
    for (name, data) in members {
        zip.start_file(*name, options).unwrap();
        zip.write_all(data).unwrap();
    }
    zip.finish().unwrap();
}

#[test]
fn unpack_from_tar_gz() {
    let dir = scratch("tar");
    let archive = dir.join("a.tar.gz");
    tar_gz(
        &archive,
        &[("LICENSE", b"license"), ("memo", b"the binary")],
    );
    let dest = dir.join("memo-0.4.7");
    unpack(&archive, &Archive::TarGz, "memo", &dest).unwrap();
    assert_eq!(fs::read(&dest).unwrap(), b"the binary");
    assert!(unpack(&archive, &Archive::TarGz, "memo.exe", &dir.join("x")).is_err());
}

#[test]
fn unpack_from_zip() {
    let dir = scratch("zip");
    let archive = dir.join("a.zip");
    zip(
        &archive,
        &[("README.md", b"readme"), ("memo.exe", b"the binary")],
    );
    let dest = dir.join("memo-0.4.7.exe");
    unpack(&archive, &Archive::Zip, "memo.exe", &dest).unwrap();
    assert_eq!(fs::read(&dest).unwrap(), b"the binary");
    assert!(unpack(&archive, &Archive::Zip, "memo", &dir.join("x")).is_err());
}

#[test]
fn unpack_rejects_garbage() {
    let dir = scratch("garbage");
    let archive = dir.join("a");
    fs::write(&archive, b"no archive").unwrap();
    assert!(unpack(&archive, &Archive::TarGz, "memo", &dir.join("x")).is_err());
    assert!(unpack(&archive, &Archive::Zip, "memo.exe", &dir.join("y")).is_err());
}

#[test]
fn other_copies_go() {
    let dir = scratch("copies");
    for name in ["memo-0.4.6", "memo-0.4.7", "memo-0.4.8.part", "notes"] {
        fs::write(dir.join(name), b"").unwrap();
    }
    fs::create_dir(dir.join("memo-dir")).unwrap();
    remove_other_copies(&dir, "memo-0.4.7").unwrap();
    let mut left: Vec<_> = fs::read_dir(&dir)
        .unwrap()
        .map(|e| e.unwrap().file_name().into_string().unwrap())
        .collect();
    left.sort();
    assert_eq!(left, ["memo-0.4.7", "memo-dir", "notes"]);
}
