//! Starts `memo lsp` for memo stores, with `memo` from the worktree's PATH.

use zed_extension_api::{self as zed, LanguageServerId, Result, Worktree};

struct Memo;

impl zed::Extension for Memo {
    fn new() -> Self {
        Memo
    }

    fn language_server_command(
        &mut self,
        _language_server_id: &LanguageServerId,
        worktree: &Worktree,
    ) -> Result<zed::Command> {
        let command = worktree
            .which("memo")
            .ok_or("memo isn't on PATH: see https://github.com/orbit-online/agent-memos")?;
        Ok(zed::Command {
            command,
            args: vec!["lsp".into()],
            env: worktree.shell_env(),
        })
    }
}

zed::register_extension!(Memo);
