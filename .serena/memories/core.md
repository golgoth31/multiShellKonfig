# Core

CLI that points `KUBECONFIG` of the current shell to a generated single-context kubeconfig.

## Source map

- `cmd/`: cobra commands; package globals (`cfgData`, `homedir`, `cfgContextsPath`, `noID`) are filled by `initConfig`.
- `pkg/konfig/`: kubeconfig load, generation, credential policy, namespace listing.
- `internal/securefs/`: confined reads and atomic writes.
- `internal/context/`, `internal/namespace/`: selection logic behind the commands.
- `pkg/shell/`: interactive picker (renders on stderr, stdout is captured by the wrapper).
- State: `~/.kube/msk/config.yaml` and `~/.kube/msk/contexts/<file ID>/<sha>/<namespace>.yaml`.

## Shell protocol

- The binary is `msk-bin`; `msk` is a Bash/Zsh function printed by `msk-bin shellwrapper`.
- `genid` creates the result file named by `MSK_REQID`; the binary writes `KUBECONFIGTOUSE:<path>` to it, or to stdout with `--no-id`.
- Diagnostics go to stderr only.

## References

- Security invariants to preserve when touching files, credentials or completion: `mem:security`.
- Languages, libraries and pinned versions: `mem:tech_stack`.
- Build, test and local run commands: `mem:suggested_commands`.
- Code and test conventions, including where the repo differs from `AGENTS.md`: `mem:conventions`.
- Checks required before finishing a change: `mem:task_completion`.
