# Tech stack

- Go; version set in `go.mod`, which CI also uses. Requires 1.27+: `uuid` is imported from the standard library.
- CLI: `spf13/cobra`. Picker: `charm.land/huh/v2`.
- Logging: `rs/zerolog`.
- Kubernetes: `k8s.io/client-go`. The code uses the external v1 kubeconfig types; `clientcmdapi` is only an intermediate for the REST config.
- YAML: `gopkg.in/yaml.v3` for the msk config, `sigs.k8s.io/yaml` for kubeconfigs.
- Release: GoReleaser on `v*.*.*` tags, linux and darwin, amd64 and arm64. Dependencies updated by Renovate.
