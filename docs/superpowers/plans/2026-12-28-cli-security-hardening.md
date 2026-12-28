# Durcissement du CLI multiShellKonfig — Plan d’implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Sécuriser les chemins et fichiers, fiabiliser les contexts/namespaces et les wrappers, et limiter les appels réseau sans réécrire le CLI.

**Architecture:** Ajouter `internal/securefs` pour le confinement et les écritures atomiques, puis faire passer `pkg/konfig` et les commandes par ces helpers. Le canal de résultat utilise un fichier temporaire privé validé ; les wrappers Bash/Zsh partagent le même protocole.

**Tech Stack:** Go 1.27.0, Cobra, `client-go`, `yaml.v3`, package standard `testing`.

**Spec:** `docs/superpowers/specs/2026-12-28-cli-security-hardening-design.md`

## Global Constraints

- Confiner les références de certificats, clés et CA au répertoire du kubeconfig.
- Écrire les fichiers sensibles en `0600` et les répertoires gérés en `0700`.
- Ne pas exécuter les plugins `exec` sans option explicite.
- Ne pas effectuer de requête réseau pendant la completion.
- Ne pas modifier les dépendances dans ce plan.
- Exécuter `gofmt`, `go test ./...` et le linter si disponible.

## Review Focus

- Un namespace, un ID ou une référence de certificat contenant `../` ou un chemin absolu est refusé avant toute lecture ou écriture.
- Un lien symbolique final ou parent ne permet pas d’écrire hors de la racine gérée.
- Un kubeconfig vide ou sans context courant retourne une erreur au lieu de paniquer.
- Un plugin `exec` et la completion ne provoquent ni processus ni requête sans opt-in explicite.
- Un argument avec espaces et une commande en échec sont transmis et retournés correctement par les wrappers.

---

### Task 1: Couche de fichiers sécurisée

**Files:**
- Create: `internal/securefs/securefs.go`
- Create: `internal/securefs/securefs_test.go`

**Interfaces:**
- Consumes: package standard `os`, `path/filepath`, `io/fs`.
- Produces:
  ```go
  func ResolveExistingWithin(baseDir, target string) (string, error)
  func SecureJoin(baseDir, name string) (string, error)
  func EnsureDir(path string) error
  func WriteFileAtomic(filename string, data []byte, perm fs.FileMode) error
  ```

- [ ] **Step 1: Write the failing tests**

```go
func TestResolveExistingWithin(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "certs"), 0700); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(base, "certs", "client.key")
	if err := os.WriteFile(key, []byte("key"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveExistingWithin(base, "certs/client.key"); err != nil {
		t.Fatalf("valid path rejected: %v", err)
	}
	for _, target := range []string{"../outside", "/etc/passwd"} {
		if _, err := ResolveExistingWithin(base, target); !errors.Is(err, ErrOutsideBase) {
			t.Errorf("target %q: expected ErrOutsideBase, got %v", target, err)
		}
	}
}

func TestSecureJoinRejectsTraversal(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"../outside", "/absolute", "a/../../outside"} {
		if _, err := SecureJoin(base, name); !errors.Is(err, ErrOutsideBase) {
			t.Errorf("name %q: expected ErrOutsideBase, got %v", name, err)
		}
	}
	if _, err := SecureJoin(base, "id/hash/default.yaml"); err != nil {
		t.Fatalf("valid relative path rejected: %v", err)
	}
}

func TestWriteFileAtomicReplacesPermissionsAndRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(filename, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(filename, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600, got %o", info.Mode().Perm())
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(link, []byte("bad"), 0600); err == nil {
		t.Fatal("expected symlink rejection")
	}
	content, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "keep" {
		t.Fatalf("symlink target changed: %q", content)
	}
}

func TestWriteFileAtomicRejectsSymlinkParent(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(link, "config.yaml")
	if err := WriteFileAtomic(filename, []byte("bad"), 0600); err == nil {
		t.Fatal("expected symlink parent rejection")
	}
	if _, err := os.Stat(filepath.Join(outside, "config.yaml")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("file created through symlink parent: %v", err)
	}
}
```

- [ ] **Step 2: Run the tests and verify they fail**

Run: `go test ./internal/securefs -v`

Expected: FAIL because the package and functions do not exist.

- [ ] **Step 3: Implement the minimal secure filesystem layer**

```go
var ErrOutsideBase = errors.New("path escapes base directory")

func ResolveExistingWithin(baseDir, target string) (string, error) {
	base, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(base, target)
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, resolved)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrOutsideBase
	}
	return resolved, nil
}

func SecureJoin(baseDir, name string) (string, error) {
	if name == "" || filepath.IsAbs(name) {
		return "", ErrOutsideBase
	}
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(base, name)
	rel, err := filepath.Rel(base, candidate)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrOutsideBase
	}
	return candidate, nil
}
```

`SecureJoin` parcourt aussi les composants existants du chemin et refuse tout lien symbolique. `EnsureDir` refuse un lien symbolique, crée les répertoires manquants avec `0700`, et applique `0700` aux répertoires gérés. `WriteFileAtomic` refuse un lien symbolique final ou parent, écrit et sync un fichier temporaire dans le même répertoire avec le mode demandé, le ferme, puis le renomme sur la destination.

- [ ] **Step 4: Run the tests and verify they pass**

Run: `go test ./internal/securefs -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/securefs
git commit -m "feat: add secure filesystem helpers"
```

### Task 2: Configuration applicative sans écrasement

**Files:**
- Modify: `cmd/root.go`
- Modify: `cmd/add.go`
- Create: `cmd/config_test.go`

**Interfaces:**
- Consumes: `internal/securefs.WriteFileAtomic`.
- Produces:
  ```go
  func loadConfig(cfgFile, contextsPath string, readFile func(string) ([]byte, error)) (config.Konfigs, error)
  func saveConfig(cfgFile string, data config.Konfigs) error
  ```

- [ ] **Step 1: Write the failing tests**

```go
func TestLoadConfigPropagatesReadError(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgFile, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	readFailure := errors.New("read failed")
	_, err := loadConfig(cfgFile, t.TempDir(), func(string) ([]byte, error) {
		return nil, readFailure
	})
	if !errors.Is(err, readFailure) {
		t.Fatalf("expected read failure, got %v", err)
	}
	content, readErr := os.ReadFile(cfgFile)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(content) != "original" {
		t.Fatalf("configuration overwritten: %q", content)
	}
}
```

- [ ] **Step 2: Run the test and verify it fails**

Run: `go test ./cmd -run TestLoadConfigPropagatesReadError -v`

Expected: FAIL because `loadConfig` does not exist.

- [ ] **Step 3: Implement loading and atomic saving**

```go
func loadConfig(cfgFile, contextsPath string, readFile func(string) ([]byte, error)) (config.Konfigs, error) {
	if err := securefs.EnsureDir(contextsPath); err != nil {
		return config.Konfigs{}, err
	}
	if err := securefs.EnsureDir(filepath.Dir(cfgFile)); err != nil {
		return config.Konfigs{}, err
	}
	data, err := readFile(cfgFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return config.Konfigs{}, err
	}
	if err == nil {
		var result config.Konfigs
		if err := yaml.Unmarshal(data, &result); err != nil {
			return config.Konfigs{}, err
		}
		return result, nil
	}
	data, err = yaml.Marshal(config.DefaultConfig)
	if err != nil {
		return config.Konfigs{}, err
	}
	if err := securefs.WriteFileAtomic(cfgFile, data, 0600); err != nil {
		return config.Konfigs{}, err
	}
	return config.DefaultConfig, nil
}

func saveConfig(cfgFile string, data config.Konfigs) error {
	encoded, err := yaml.Marshal(data)
	if err != nil {
		return err
	}
	return securefs.WriteFileAtomic(cfgFile, encoded, 0600)
}
```

`initConfig` creates managed directories with `securefs.EnsureDir`, passes `os.ReadFile` to `loadConfig`, and propagates its error. `addCmd` calls `saveConfig` instead of `os.WriteFile`.

- [ ] **Step 4: Run the tests**

Run: `go test ./cmd -v`

Expected: PASS, including the existing `add` tests.

- [ ] **Step 5: Commit**

```bash
git add cmd/root.go cmd/add.go cmd/config_test.go
git commit -m "fix: preserve config on read errors"
```

### Task 3: Validation des kubeconfigs et génération des contexts

**Files:**
- Modify: `pkg/konfig/konfig.go`
- Modify: `pkg/konfig/utils.go`
- Create: `pkg/konfig/konfig_test.go`
- Create: `internal/context/context_test.go`

**Interfaces:**
- Consumes: `internal/securefs`.
- Produces:
  ```go
  func ValidateNamespace(namespace string) error
  func ValidateFileID(id string) error
  func (ctx *Context) ResolveContext(selection string) (*konfig.Konfig, string, error)
  ```

- [ ] **Step 1: Write the failing tests**

```go
func TestValidateNamespace(t *testing.T) {
	for _, valid := range []string{"default", "team-a", "a"} {
		if err := ValidateNamespace(valid); err != nil {
			t.Errorf("valid namespace %q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "../outside", "/tmp", "team/a", "Team"} {
		if err := ValidateNamespace(invalid); err == nil {
			t.Errorf("invalid namespace %q accepted", invalid)
		}
	}
}

func TestValidateFileID(t *testing.T) {
	for _, valid := range []string{"valid-id", "123e4567-e89b-12d3-a456-426614174000"} {
		if err := ValidateFileID(valid); err != nil {
			t.Errorf("valid ID %q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", ".", "..", "../outside", "a/b", `a\\b`} {
		if err := ValidateFileID(invalid); err == nil {
			t.Errorf("invalid ID %q accepted", invalid)
		}
	}
}

func TestGenerateRejectsMissingContext(t *testing.T) {
	k := &Konfig{FileID: "valid-id", Content: &kubeClientConfig.Config{}}
	if _, _, err := k.Generate("missing", t.TempDir()); err == nil {
		t.Fatal("expected missing context error")
	}
}

func TestResolveContextWithAtSigns(t *testing.T) {
	ctx := &Context{KonfigList: []*konfig.Konfig{{
		FileID: "id", FilePath: "/tmp/config@one.yaml",
		Content: &kubeClientConfig.Config{Contexts: []kubeClientConfig.NamedContext{{
			Name: "context@one",
		}}}},
	}}}
	selection := "context@one@/tmp/config@one.yaml"
	unit, name, err := ctx.ResolveContext(selection)
	if err != nil {
		t.Fatal(err)
	}
	if unit.FileID != "id" || name != "context@one" {
		t.Fatalf("wrong resolution: %#v %q", unit, name)
	}
}
```

- [ ] **Step 2: Run the tests and verify they fail**

Run: `go test ./pkg/konfig ./internal/context -v`

Expected: FAIL because validation and `ResolveContext` do not exist.

- [ ] **Step 3: Implement validation and safe generation**

```go
var namespacePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func ValidateNamespace(namespace string) error {
	if len(namespace) > 63 || !namespacePattern.MatchString(namespace) {
		return fmt.Errorf("invalid namespace %q", namespace)
	}
	return nil
}

func ValidateFileID(id string) error {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\\`) {
		return fmt.Errorf("invalid file ID %q", id)
	}
	return nil
}

func (ctx *Context) ResolveContext(selection string) (*konfig.Konfig, string, error) {
	for _, unit := range ctx.KonfigList {
		for _, candidate := range unit.Content.Contexts {
			if fmt.Sprintf("%s@%s", candidate.Name, unit.FilePath) == selection {
				return unit, candidate.Name, nil
			}
		}
	}
	return nil, "", errors.New("context not found")
}
```

`Generate` returns an error for a missing context, authinfo or cluster. It validates `FileID` and the namespace, resolves external files with `ResolveExistingWithin`, and builds both output and `last-namespace` paths with `SecureJoin`. `SaveContextFile` uses `EnsureDir` and `WriteFileAtomic` for both output files.

- [ ] **Step 4: Run the tests**

Run: `go test ./pkg/konfig ./internal/context -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add pkg/konfig internal/context
git commit -m "fix: confine kubeconfig paths and contexts"
```

### Task 4: Namespaces, contexte courant et plugins exec

**Files:**
- Modify: `cmd/context.go`
- Modify: `cmd/namespace.go`
- Modify: `internal/namespace/namespace.go`
- Modify: `pkg/konfig/utils.go`
- Create: `pkg/konfig/namespaces_test.go`

**Interfaces:**
- Consumes: `ValidateNamespace`, `ResolveContext`, `securefs`.
- Produces:
  ```go
  func GetNSList(ctx context.Context, currentKonfigFile string, allowExec bool) (string, []string, error)
  func (ns *Namespace) GetNsList(ctx context.Context, allowExec bool) (string, []string, error)
  func (ns *Namespace) CurrentNamespace() (string, error)
  ```

- [ ] **Step 1: Write the failing tests**

```go
func TestGetNSListRejectsMissingCurrentContext(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(filename, []byte("apiVersion: v1\nkind: Config\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := GetNSList(context.Background(), filename, false); err == nil {
		t.Fatal("expected missing current context error")
	}
}

func TestGetNSListRejectsExecWithoutOptIn(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config")
	content := []byte(`apiVersion: v1
kind: Config
current-context: test
contexts:
- name: test
  context:
    cluster: cluster
    user: user
clusters:
- name: cluster
  cluster:
    server: https://127.0.0.1:1
users:
- name: user
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: /bin/sh
      args: ["-c", "exit 99"]
`)
	if err := os.WriteFile(filename, content, 0600); err != nil {
		t.Fatal(err)
	}
	_, _, err := GetNSList(context.Background(), filename, false)
	if !errors.Is(err, errExecPluginDisabled) {
		t.Fatalf("expected errExecPluginDisabled, got %v", err)
	}
}
```

- [ ] **Step 2: Run the test and verify it fails**

Run: `go test ./pkg/konfig -run TestGetNSListRejectsExecWithoutOptIn -v`

Expected: FAIL because the new signature and error do not exist.

- [ ] **Step 3: Implement safe namespace loading**

```go
var errExecPluginDisabled = errors.New("exec credential plugin requires --allow-exec")

func GetNSList(ctx context.Context, currentKonfigFile string, allowExec bool) (string, []string, error) {
	raw, err := clientcmd.LoadFromFile(currentKonfigFile)
	if err != nil {
		return "", nil, err
	}
	current, ok := raw.Contexts[raw.CurrentContext]
	if !ok || current == nil {
		return "", nil, fmt.Errorf("current context %q not found", raw.CurrentContext)
	}
	auth, ok := raw.AuthInfos[current.AuthInfo]
	if !ok || auth == nil {
		return "", nil, fmt.Errorf("auth info %q not found", current.AuthInfo)
	}
	if auth.Exec != nil && !allowExec {
		return "", nil, errExecPluginDisabled
	}
	restConfig, err := clientcmd.NewDefaultClientConfig(*raw, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		return "", nil, err
	}
	restConfig.Timeout = 10 * time.Second
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return "", nil, err
	}
	list, err := clientset.CoreV1().Namespaces().List(requestCtx, metav1.ListOptions{})
	if err != nil {
		return "", nil, err
	}
	namespaces := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		namespaces = append(namespaces, item.Name)
	}
	return current.Namespace, namespaces, nil
}
```

`CurrentNamespace` reads only the local kubeconfig and returns an error for a missing current context. The namespace completion calls `CurrentNamespace`, never `GetNSList`. `namespaceCmd` declares `--allow-exec` as a boolean flag defaulting to `false` and reads it with `cmd.Flags().GetBool("allow-exec")`. The explicit no-argument namespace command passes `cmd.Context()` and that flag value to `nsObj.GetNsList`.

`cmd/context.go` replaces `strings.Split` with `ResolveContext`. `cmd/namespace.go` validates the namespace, selects the current context instead of index `0`, and builds its output path with `SecureJoin`.

- [ ] **Step 4: Run the tests**

Run: `go test ./pkg/konfig ./internal/namespace ./cmd -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/context.go cmd/namespace.go internal/namespace pkg/konfig
git commit -m "fix: secure namespace listing and context selection"
```

### Task 5: Canal de résultat privé et wrappers

**Files:**
- Modify: `cmd/genid.go`
- Modify: `cmd/context.go`
- Modify: `cmd/namespace.go`
- Modify: `cmd/shellwrapper.go`
- Create: `cmd/result.go`
- Create: `cmd/result_test.go`
- Create: `cmd/shellwrapper_test.go`

**Interfaces:**
- Consumes: `internal/securefs.WriteFileAtomic`.
- Produces:
  ```go
  func newRequestFile() (string, error)
  func writeCommandResult(requestID, kubeconfigPath string) error
  ```

- [ ] **Step 1: Write the failing tests**

```go
func TestWriteCommandResultRejectsArbitraryPath(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "result")
	if err := writeCommandResult(outside, "/tmp/config"); err == nil {
		t.Fatal("expected arbitrary request path rejection")
	}
	if _, err := os.Stat(outside); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("outside file was created: %v", err)
	}
}

func TestNewRequestFileCreatesPrivateResult(t *testing.T) {
	filename, err := newRequestFile()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(filename))
	info, err := os.Stat(filepath.Dir(filename))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Fatalf("expected private directory 0700, got %o", info.Mode().Perm())
	}
	if err := writeCommandResult(filename, "/tmp/config"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "KUBECONFIGTOUSE:/tmp/config" {
		t.Fatalf("unexpected result %q", content)
	}
}
```

- [ ] **Step 2: Run the tests and verify they fail**

Run: `go test ./cmd -run 'TestWriteCommandResult|TestNewRequestFile' -v`

Expected: FAIL because the result helpers do not exist.

- [ ] **Step 3: Implement the private request channel**

```go
func newRequestFile() (string, error) {
	dir, err := os.MkdirTemp("", "msk-")
	if err != nil {
		return "", err
	}
	filename := filepath.Join(dir, "result")
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if err := file.Close(); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return filename, nil
}

func writeCommandResult(requestID, kubeconfigPath string) error {
	clean := filepath.Clean(requestID)
	if clean != requestID || filepath.Dir(filepath.Dir(clean)) != filepath.Clean(os.TempDir()) || filepath.Base(clean) != "result" {
		return errors.New("invalid request path")
	}
	if !strings.HasPrefix(filepath.Base(filepath.Dir(clean)), "msk-") {
		return errors.New("invalid request directory")
	}
	info, err := os.Lstat(filepath.Dir(clean))
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != 0700 {
		return errors.New("unsafe request directory")
	}
	return securefs.WriteFileAtomic(clean, []byte("KUBECONFIGTOUSE:"+kubeconfigPath), 0600)
}
```

`genidCmd` becomes `RunE`, calls `newRequestFile`, prints its path, and returns errors instead of dereferencing a nil file. `context` and `namespace` call `writeCommandResult` in normal mode and write `KUBECONFIGTOUSE:<path>` to stdout in `--no-id` mode.

- [ ] **Step 4: Replace both wrapper templates**

```sh
msk() {
  export MSK_REQID="$(msk-bin genid)"
  res=$(msk-bin "$@")
  status=$?
  if [[ -n "${MSK_REQID:-}" && -f "${MSK_REQID}" ]]; then
    file_res=$(cat "${MSK_REQID}")
    if [[ -n "${file_res}" ]]; then
      res="${file_res}"
    fi
  fi
  if [[ "${res}" == KUBECONFIGTOUSE:* ]]; then
    export KUBECONFIG="${res#KUBECONFIGTOUSE:}"
  elif [[ -n "${res}" ]]; then
    printf '%s\n' "${res}"
  fi
  if [[ -n "${MSK_REQID:-}" ]]; then
    rm -f "${MSK_REQID}"
    rmdir "${MSK_REQID%/*}"
  fi
  unset MSK_REQID
  return "${status}"
}
```

Use this template for both Bash and Zsh. Integration tests use a fake `msk-bin` to verify that an argument containing spaces arrives unchanged and that exit status `42` is returned.

- [ ] **Step 5: Run all tests**

Run: `go test ./cmd -v`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add cmd/genid.go cmd/context.go cmd/namespace.go cmd/shellwrapper.go cmd/result.go cmd/result_test.go cmd/shellwrapper_test.go
git commit -m "fix: secure shell result channel"
```

### Task 6: Vérification finale

- [ ] **Step 1: Format the changed Go files**

Run: `gofmt -w cmd internal pkg`

- [ ] **Step 2: Run the complete test suite**

Run: `go test ./...`

Expected: PASS.

- [ ] **Step 3: Run the project linter if available**

Run: `golangci-lint run`

Expected: no new findings attributable to this plan.

- [ ] **Step 4: Review the final diff**

Run: `git diff --check HEAD~5 HEAD`

Expected: no output.
