// The release the stable job of .github/workflows/release.yaml pins on the
// branch stable. Empty elsewhere, where the extension starts no memo.
pub const VERSION: &str = "0.4.9";
pub const CHECKSUMS: &str = r#"3f00c348dc19983b0ac8d1ce3cd75980e5511d90d2a8475990d257afc9fe9929  agent-memos_0.4.9_darwin_amd64.tar.gz
446d3f2d5fca727b12178281197fa19a353ba771bc6ce01778400ec5268fa037  agent-memos_0.4.9_darwin_arm64.tar.gz
aff66b1ff13b6e134b8771baba6a6f90dcccf6978ea3e6f06c95a58d75cbfa8c  agent-memos_0.4.9_linux_amd64.tar.gz
a4826e82799cdae0467eb1d2e04a14d4aed2c9dfa21974af80f48cfe8ea005de  agent-memos_0.4.9_linux_arm64.tar.gz
d29391c52a47536d2fff9cebea0e6a46a642674253eddc7d9bd6f80b5ad0d150  agent-memos_0.4.9_windows_amd64.zip
c2a8584e0b1a0af80d17da8161127dd62ca169ec2f5d7a48e11a93a8d14f3dee  agent-memos_0.4.9_windows_arm64.zip
5af610c6eebc7a4480a8fb6b382d9db532a51564c62687f9d64bfcc2874de9e3  config.schema.json
355b469ead10efb6a265eb18626936e35c201e1eb78c35c5d14be1044b8e9277  darwin.arm64.memo.tar.gz
327f477e763d0168883bd961fb763b0ece88e02b6d91ce8d7511be2a44a971b0  darwin.x64.memo.tar.gz
6dc02f8eeeb9dedb65bcb80356ebb081e7d2db1d0d9d6662402ebc55778b8ab8  linux.arm64.memo.tar.gz
e37340e10cd0b991c66b996ad5a80f0110a616b64f652fba91a4758706ebe478  linux.x64.memo.tar.gz
2726f0a511f693070f96d71e2cb24690bbfed6bf0e99145b83cfc1aa1fd0cbf6  memo.mcpb
afa1792138cdd1818ba7a21510f5257fe8783755d2c43699e188eeba78ebe971  win32.arm64.memo.zip
d93df0807eac4e8feff79371846e022c7348809ba3196469b7457cf985174094  win32.x64.memo.zip
"#;
