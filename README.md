# multiShellKonfig

Freely inspired by [konf-go](https://github.com/SimonTheLeg/konf-go)

## Install

Download the needed binary from the [release page](https://github.com/golgoth31/multiShellKonfig/releases) and save it as **msk-bin** somewhere in your **$PATH**.

```sh
curl -fsL -o msk-bin https://github.com/golgoth31/multiShellKonfig/releases/download/v0.0.4/msk-bin_v0.0.4_darwin_arm64
chmod +x msk-bin
mv msk-bin <bin path\>
```

## How to use

Source the wapper for the needed shell:

```sh
source <(msk-bin shellwrapper zsh) # or bash
```

After an upgrade, open a new shell to load the new wrapper.

Source the completion for the needed shell:

```sh
source <(msk-bin completion zsh) # or bash
```

To enter a new context:

```sh
msk context (or ctx)
```

To enter a new namespace:

```sh
msk namespace (or ns)
```

You can define some alias for convinience, for example:

```sh
alias kns="msk namespace"
alias kctx="msk context"
```

Namespace completion is offline and only suggests the current namespace. Run `msk ns` without arguments to list the namespaces of the cluster.

## Security

A kubeconfig can run commands and read files, so msk refuses two things by default:

- **Exec credential plugins** (for example `aws` or `gke-gcloud-auth-plugin`), which run a local command. If you trust the kubeconfig, pass `--allow-exec` to `msk context`, and to `msk namespace` when it lists namespaces. `msk namespace <name>` does not need it.
- **Credential files outside the kubeconfig directory** (`certificate-authority`, `client-certificate`, `client-key` and `tokenFile`), including through `..` or a symbolic link. Pass `--allow-external-files` to `msk context` or `msk namespace` to read them. This is typically needed for minikube.

Credential files are copied into the generated kubeconfig. After a `tokenFile` rotation, run `msk context` again.

`~/.kube` and `~/.kube/msk` can be symbolic links, but msk does not write through a link below `~/.kube/msk`, such as a symlinked `config.yaml`.

## To do

- allow to call 1 specific context
- clean old contexts
- context completion
- tests
