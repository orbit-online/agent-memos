// The release the stable job of .github/workflows/release.yaml pins on the
// branch stable. Empty elsewhere, where the extension starts no memo.
pub const VERSION: &str = "0.4.8";
pub const CHECKSUMS: &str = r#"3579e090cb89e6bdae77740c57da315526e979a58ffa9f1c01c2d8bd2a6ace19  agent-memos_0.4.8_darwin_amd64.tar.gz
f6581af9e8d9446b755ba56d629a740e046d6939963ed22cd8734006ad2ff184  agent-memos_0.4.8_darwin_arm64.tar.gz
6e36e922c7b645a2efc56f5273a26f65f5b01c458dd0741638f0e7a5299e5444  agent-memos_0.4.8_linux_amd64.tar.gz
65f012c8f3a078b478edb6faea881365427b72886f12ab79919c41fd736908a9  agent-memos_0.4.8_linux_arm64.tar.gz
bc9e53aa69a5d5d7575953590ca50bc5bec59108f38a48e9b907fff0407424fb  agent-memos_0.4.8_windows_amd64.zip
af9c7989b341d3237788634f0734bf665e07d026fb033a6146f1250d4fbc8dda  agent-memos_0.4.8_windows_arm64.zip
5af610c6eebc7a4480a8fb6b382d9db532a51564c62687f9d64bfcc2874de9e3  config.schema.json
9241a54892ac115cd47feb4910f4782e539e24250882cee6674ebd393685a7d5  darwin.arm64.memo.tar.gz
a2525bc4b3f341e0e8d217c52bd1485f7d96dcca46ff48c61871ae46b58bc492  darwin.x64.memo.tar.gz
a34adc13dd0507d9b7c2b9e4b85ef4f3f00db046944fbfdc02e03a32a026af64  linux.arm64.memo.tar.gz
22b98319cceaf5013b6c1965d92bd756f94a5bd14fa3cb9c3a6f94f91ae25b75  linux.x64.memo.tar.gz
0f5bb20fc9192ef15bfa90cb8bcd97c5072996c508a9f1a53f6c7b54514e6254  memo.mcpb
77373b9249bbd646b9b90e22f7e64babedc7db6586580fc27096b5a5cf647564  win32.arm64.memo.zip
2cc95b5f5b7b2f9832d1c941a4be47a03e0d1d22325063587736f7d353087faa  win32.x64.memo.zip
"#;
