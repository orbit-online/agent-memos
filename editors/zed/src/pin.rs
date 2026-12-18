// The release the stable job of .github/workflows/release.yaml pins on the
// branch stable. Empty elsewhere, where the extension starts no memo.
pub const VERSION: &str = "0.5.0";
pub const CHECKSUMS: &str = r#"5c3dd2d55324b3c526ac9d0d65075adc966f57a0cb9981fe4ce5d44c15aef015  agent-memos_0.5.0_darwin_amd64.tar.gz
a58fa2aff55164324c5bb7a37ffdfb2a62ce794e4008854ff859aebd77b681b3  agent-memos_0.5.0_darwin_arm64.tar.gz
5852028a9a466fd7c218651cc1ce59a0004b2d391b921be2052910b297671e90  agent-memos_0.5.0_linux_amd64.tar.gz
13d1aa1da6e3947f1e3df4c454fff4d8f86c3e2989cd554531d8facb73a42c58  agent-memos_0.5.0_linux_arm64.tar.gz
be0ce6fa2266fd5499bc6ddfbbc1f3e7bbfb8ee92f4fbba314b0793e86668e84  agent-memos_0.5.0_windows_amd64.zip
eff324da363789a12c8281d5b6ff3285feb4936e09623686535b21563fb08ef5  agent-memos_0.5.0_windows_arm64.zip
5af610c6eebc7a4480a8fb6b382d9db532a51564c62687f9d64bfcc2874de9e3  config.schema.json
dbe92535c9bae8d2707949c425ac79b9508b5fdd7b6aa08a6d8145040ca2336a  darwin.arm64.memo.tar.gz
6efc9f956c23aff89a4f9dfb78e0423346c7c697a0fdaa13cb9f155bb2833c85  darwin.x64.memo.tar.gz
1dbbaab641a750d8aa968747d3c31548854a205b7b3f01e3aa35ae6c9e1eebee  linux.arm64.memo.tar.gz
5b0ebca201b9a77645c2a110604444804113398e45d3f2840f1d3c69483ffcd8  linux.x64.memo.tar.gz
15547b9d75d6bdc93742d2713e12bd5ffd7d2fd6d37c2cc11e1806ffb3b75988  memo.mcpb
91334a48f405476bb082aa1e593088bb9212ed469d2339fd675edbc74b83dc76  win32.arm64.memo.zip
76b17daf368a57af419d970224c530b182a50c2b252f2c3bf5ccddc0bf966e66  win32.x64.memo.zip
"#;
