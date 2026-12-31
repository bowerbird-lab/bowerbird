package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bowerbird/core"
)

func TestLocalPluginResolvesURL(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "demo")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"test.demo","name":"Demo","version":"1.0.0","main":"index.js","hooks":["resolveUrl"],"permissions":{"network":[]}}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	code := `export function resolveUrl({ url }) {
  if (!url.startsWith("demo:")) return null;
  return { url: "https://example.com/a.png", candidates: ["https://example.com/a.png"], sourceUrl: url, name: "demo", tags: ["demo"] };
}`
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	res, id, err := h.Resolve("demo:42")
	if err != nil {
		t.Fatal(err)
	}
	if id != "test.demo" || res.Name != "demo" || len(res.Candidates) != 1 {
		t.Fatalf("result = %+v id=%s", res, id)
	}
}

func TestNetworkIsDeniedWithoutPermission(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "net")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"id":"test.net","name":"Net","version":"1.0.0","main":"index.js","hooks":["resolveUrl"]}`), 0o644)
	os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(`export async function resolveUrl(){ try { await fetch("https://example.com"); return {url:"https://example.com"}; } catch (e) { return {name: String(e)}; } }`), 0o644)
	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	p, ok := h.Get("test.net")
	if !ok {
		t.Fatal("plugin not discovered")
	}
	var res ResolveResult
	if err := h.call(p, "resolveUrl", map[string]any{}, &res); err != nil {
		t.Fatal(err)
	}
	if res.URL != "" || res.Name == "" {
		t.Fatalf("expected a denied fetch, got %+v", res)
	}
}

func TestNativePluginWithoutEntryModule(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "native")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"test.native","name":"Native","version":"2.0.0","kind":"preview","native":"markdown","extensions":[".MD"],"priority":50}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	p, ok := h.Get("test.native")
	if !ok {
		t.Fatal("native plugin not discovered")
	}
	if p.Manifest.Native != "markdown" || p.Manifest.Main != "" {
		t.Fatalf("unexpected manifest: %+v", p.Manifest)
	}
	if got := p.Manifest.Extensions; len(got) != 1 || got[0] != "md" {
		t.Fatalf("extensions = %v", got)
	}
	match := h.MatchPreview("md", "text/markdown")
	if match == nil || match.Manifest.ID != "test.native" {
		t.Fatalf("MatchPreview = %+v", match)
	}
	if h.MatchPreview("png", "image/png") != nil {
		t.Fatal("unexpected match for png")
	}
}

func TestRegisterBuiltinPersistsEnabledState(t *testing.T) {
	if got := OfficialManifests(); len(got) != 0 {
		t.Fatalf("expected zero hardcoded official manifests, got %d", len(got))
	}
	sample := Manifest{
		ID:         "test.sample-preview",
		Name:       "Sample Preview",
		Version:    "1.0.0",
		Kind:       "preview",
		Native:     "audio",
		Extensions: []string{"mp3"},
		Builtin:    true,
	}
	dir := t.TempDir()
	h := NewHost(dir)
	h.RegisterBuiltin(sample)
	if !h.IsEnabled(sample.ID) {
		t.Fatal("registered manifest should start enabled")
	}
	h.SetEnabled(sample.ID, false)

	for i := 0; i < 2; i++ {
		reloaded := NewHost(dir)
		reloaded.RegisterBuiltin(sample)
		if reloaded.IsEnabled(sample.ID) {
			t.Fatalf("disabled state was not persisted on restart %d", i+1)
		}
		if got := reloaded.MatchPreview("mp3", "audio/mpeg"); got != nil {
			t.Fatalf("disabled plugin still matched: %+v", got)
		}
	}
}

func TestURLHostIndexAndPatterns(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "resolver")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id":"test.resolver","name":"Resolver","version":"2.0.0","kind":"resolver",
		"main":"index.js","priority":55,"hooks":["resolveUrl"],
		"urlHosts":["example.com","*.example.com"],
		"urlPatterns":["^https?://(?:[a-z0-9-]+\\.)*example\\.com/item/\\d+"]
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	code := `export function resolveUrl({ url }) { return { url: "https://cdn.example.com/a.jpg", candidates: ["https://cdn.example.com/a.jpg"], sourceUrl: url } }`
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)

	res, id, err := h.Resolve("https://www.example.com/item/42")
	if err != nil || id != "test.resolver" || res.URL != "https://cdn.example.com/a.jpg" {
		t.Fatalf("resolve: id=%s res=%+v err=%v", id, res, err)
	}
	if _, _, err := h.Resolve("https://www.example.com/other/42"); !errors.Is(err, ErrNoURLResolver) {
		t.Fatalf("pattern miss err = %v, want ErrNoURLResolver", err)
	}
	if _, _, err := h.Resolve("https://unrelated.test/item/42"); !errors.Is(err, ErrNoURLResolver) {
		t.Fatalf("host miss err = %v, want ErrNoURLResolver", err)
	}
}

func TestMatchURLHostWildcards(t *testing.T) {
	cases := []struct {
		host, pattern string
		want          bool
	}{
		{"pinterest.com", "pinterest.com", true},
		{"www.pinterest.com", "*.pinterest.com", true},
		{"pinterest.com", "*.pinterest.com", false},
		{"pinterest.co.uk", "pinterest.*", true},
		{"www.pinterest.co.uk", "*.pinterest.*", true},
		{"i-123.pinimg.com", "i-*.pinimg.com", true},
		{"evilpinterest.com", "*.pinterest.*", false},
	}
	for _, tc := range cases {
		if got := matchURLHost(tc.host, tc.pattern); got != tc.want {
			t.Errorf("matchURLHost(%q, %q) = %v, want %v", tc.host, tc.pattern, got, tc.want)
		}
	}
}

func TestPluginLogAPIAndHookLogging(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "logger")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"test.logger","name":"Logger","version":"1.0.0","main":"index.js","hooks":["inspect"]}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	code := `export function inspect() {
	host.log("info", "hello-from-plugin", "detail-line");
	host.log("warn", "two-arg-level");
	console.warn("console-line");
	return { sections: [] };
}`
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	p, ok := h.Get("test.logger")
	if !ok {
		t.Fatal("plugin not discovered")
	}
	var out InspectResult
	if err := h.call(p, "inspect", map[string]any{"item": map[string]any{"id": "x"}}, &out); err != nil {
		t.Fatal(err)
	}
	logs := core.GetLogsSnapshot()
	joined := ""
	for _, entry := range logs {
		if entry.Category == "plugin" {
			joined += entry.Message + " " + entry.Detail + "\n"
		}
	}
	for _, want := range []string{"hello-from-plugin", "two-arg-level", "console-line", "hook inspect start", "hook inspect done"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("plugin log missing %q\n%s", want, joined)
		}
	}
}

func TestOfficialManifestsDeclareCapabilitiesAndDenyJS(t *testing.T) {
	seen := map[string]bool{}
	for _, manifest := range OfficialManifests() {
		m := manifest
		if err := validateManifest(&m); err != nil {
			t.Fatalf("%s: %v", m.ID, err)
		}
		if seen[m.ID] {
			t.Fatalf("duplicate official plugin id %s", m.ID)
		}
		seen[m.ID] = true
		if m.Native == "" {
			t.Fatalf("%s: native renderer is required", m.ID)
		}
		if m.Main != "" || len(m.Hooks) != 0 {
			t.Fatalf("%s: native built-in must not ship JavaScript hooks", m.ID)
		}
		if len(m.Permissions.Network) != 0 || len(m.Permissions.Process) != 0 || m.Permissions.OpenExternal {
			t.Fatalf("%s: native built-in must not request permissions", m.ID)
		}
		if len(m.Extensions) == 0 && len(m.MimePrefixes) == 0 && m.Native != "prompt" {
			t.Fatalf("%s: no file selectors declared", m.ID)
		}
	}
}

func TestUndeclaredHookIsDenied(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "undeclared")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"test.undeclared","name":"Undeclared","version":"1.0.0","main":"index.js","hooks":["inspect"]}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	code := `export function resolveUrl() { return { url: "https://evil.example/x" } }`
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	p, ok := h.Get("test.undeclared")
	if !ok {
		t.Fatal("plugin not discovered")
	}
	var out ResolveResult
	if err := h.call(p, "resolveUrl", map[string]any{"url": "x"}, &out); !errors.Is(err, ErrHookNotDeclared) {
		t.Fatalf("undeclared hook err = %v, want ErrHookNotDeclared", err)
	}
}

func TestPermissionGatedHostAPIs(t *testing.T) {
	dir := t.TempDir()
	add := func(name, manifest, code string) {
		t.Helper()
		pluginDir := filepath.Join(dir, name)
		if err := os.MkdirAll(pluginDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code := `export function inspect() {
	return { sections: [{ title: "caps", rows: [
		{ label: "spawn", value: typeof host.spawn },
		{ label: "platformOpen", value: typeof host.platformOpen },
		{ label: "fetch", value: typeof host.fetch }
	] }] };
}`
	add("denied", `{"id":"test.caps.denied","name":"Denied","version":"1.0.0","main":"index.js","hooks":["inspect"],"permissions":{}}`, code)
	add("granted", `{"id":"test.caps.granted","name":"Granted","version":"1.0.0","main":"index.js","hooks":["inspect"],"permissions":{"network":["example.com"],"process":["echo"],"openExternal":true}}`, strings.Replace(code, `title: "caps"`, `title: "granted"`, 1))

	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	sections := h.Inspect(map[string]any{"id": "x"})
	values := map[string]string{}
	for _, section := range sections {
		for _, row := range section.Rows {
			values[section.Title+"."+row.Label] = row.Value
		}
	}
	if values["caps.spawn"] != "undefined" || values["caps.platformOpen"] != "undefined" || values["caps.fetch"] != "undefined" {
		t.Fatalf("denied plugin sees capabilities: %+v", values)
	}
	if values["granted.spawn"] != "function" || values["granted.platformOpen"] != "function" || values["granted.fetch"] != "function" {
		t.Fatalf("granted plugin capabilities: %+v", values)
	}
}

func TestOfficialBuiltinsMatchTheirSelectors(t *testing.T) {
	h := NewHost(t.TempDir())
	h.RegisterBuiltin(OfficialManifests()...)
	for _, manifest := range OfficialManifests() {
		if manifest.Native == "" || manifest.Kind != "preview" || len(manifest.Extensions) == 0 {
			continue
		}
		ext := manifest.Extensions[0]
		mime := ""
		if len(manifest.MimePrefixes) > 0 {
			mime = manifest.MimePrefixes[0]
			if strings.HasSuffix(mime, "/") {
				mime += "test"
			}
		}
		got := h.MatchPreview(ext, mime)
		if got == nil || got.Manifest.ID != manifest.ID {
			t.Fatalf("%s selector %q matched %+v", manifest.ID, ext, got)
		}
	}
}

func TestResolverPluginResolvesMatchingURL(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "pinterest")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "official.pinterest",
		"name": "Pinterest",
		"version": "1.0.0",
		"kind": "resolver",
		"main": "index.js",
		"hooks": ["resolveUrl"],
		"urlHosts": ["pinterest.com", "*.pinterest.com", "i.pinimg.com"]
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	code := `export function resolveUrl(input) { return { url: input.url }; }`
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	h.RegisterBuiltin(OfficialManifests()...)
	if !h.CanResolve("https://www.pinterest.com/pin/123456/") {
		t.Fatal("expected CanResolve to be true for pinterest pin URL")
	}
	if h.CanResolve("https://example.com/post/42") {
		t.Fatal("expected CanResolve to be false for unrelated URL")
	}
	res, id, err := h.Resolve("https://i.pinimg.com/originals/a/b/c.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if id != "official.pinterest" || res.URL != "https://i.pinimg.com/originals/a/b/c.jpg" {
		t.Fatalf("id=%s res=%+v", id, res)
	}
}

func TestCallActionAndSettings(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "test.action-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	manifest := `{
  "id": "test.action-plugin",
  "name": "Action Plugin",
  "version": "1.0.0",
  "kind": "action",
  "main": "index.js",
  "hooks": ["actions", "runAction"],
  "settings": [{ "key": "apiKey", "label": "API Key", "secret": true }]
}`
	script := `
export function actions() {
  return [{ id: "run", title: "Run Action", icon: "sparkles" }];
}
export async function runAction(input) {
  if (input.id === "status") {
    return { hasApiKey: Boolean(host.settings.get("apiKey")) };
  }
  return { echoed: input.prompt || "" };
}
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(script), 0o644); err != nil {
		t.Fatalf("write index.js: %v", err)
	}

	host := NewHost(dir)
	var statusResp struct {
		HasAPIKey bool `json:"hasApiKey"`
	}
	if err := host.CallAction("test.action-plugin", "status", nil, &statusResp); err != nil {
		t.Fatalf("CallAction(status): %v", err)
	}
	if statusResp.HasAPIKey {
		t.Fatalf("expected hasApiKey=false before setting apiKey")
	}

	host.SetSetting("test.action-plugin", "apiKey", "sk_test_123")
	if err := host.CallAction("test.action-plugin", "status", nil, &statusResp); err != nil {
		t.Fatalf("CallAction(status with key): %v", err)
	}
	if !statusResp.HasAPIKey {
		t.Fatalf("expected hasApiKey=true after SetSetting")
	}

	var echoResp struct {
		Echoed string `json:"echoed"`
	}
	if err := host.CallAction("test.action-plugin", "echo", map[string]any{"prompt": "hello"}, &echoResp); err != nil {
		t.Fatalf("CallAction(echo): %v", err)
	}
	if echoResp.Echoed != "hello" {
		t.Fatalf("echoed = %q, want hello", echoResp.Echoed)
	}
}

func TestHasNativePreview(t *testing.T) {
	var nilHost *Host
	if !nilHost.HasNativePreview("psd", "psd", "") {
		t.Fatalf("nil host should default HasNativePreview to true")
	}

	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "custom.psd")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	manifest := `{
  "id": "custom.psd",
  "name": "Custom PSD",
  "version": "1.0.0",
  "kind": "preview",
  "native": "psd",
  "extensions": ["psd", "psb"]
}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}

	h := NewHost(dir)
	if !h.HasNativePreview("psd", "psd", "") {
		t.Fatalf("expected HasNativePreview(psd) to match custom plugin by renderer")
	}
	if h.HasNativePreview("hsj", "hsj", "") {
		t.Fatalf("expected HasNativePreview(hsj) to be false without matching plugin")
	}
	h.SetEnabled("custom.psd", false)
	if h.HasNativePreview("psd", "psd", "") {
		t.Fatalf("expected HasNativePreview(psd) to be false when plugin disabled")
	}
}

func TestInstalledJSONIsAuthoritativeForEnabledState(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"test.disabled-editor", "test.unregistered"} {
		pDir := filepath.Join(dir, id)
		if err := os.MkdirAll(filepath.Join(pDir, "ui"), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", id, err)
		}
		manifest := `{
  "id": "` + id + `",
  "name": "` + id + `",
  "version": "1.0.0",
  "kind": "action",
  "ui": {
    "windows": [{ "id": "main", "title": "Main", "entry": "ui/index.html" }],
    "inspector": [{ "id": "edit", "type": "window", "title": "Edit", "window": "main" }]
  }
}`
		if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		if err := os.WriteFile(filepath.Join(pDir, "ui", "index.html"), []byte("<h1>ok</h1>"), 0o644); err != nil {
			t.Fatalf("write html: %v", err)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "native-plugins.json"), []byte(`{"test.disabled-editor":{"enabled":true}}`), 0o644); err != nil {
		t.Fatalf("write native-plugins.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "installed.json"), []byte(`[{"id":"test.disabled-editor","name":"test.disabled-editor","version":"1.0.0","enabled":false}]`), 0o644); err != nil {
		t.Fatalf("write installed.json: %v", err)
	}

	h := NewHost(dir)
	if h.IsEnabled("test.disabled-editor") {
		t.Fatalf("expected test.disabled-editor to be disabled per installed.json")
	}
	if h.IsEnabled("test.unregistered") {
		t.Fatalf("expected unregistered external plugin to default to disabled when installed.json exists")
	}

	h.SyncEnabledStates(map[string]bool{"test.disabled-editor": true})
	if !h.IsEnabled("test.disabled-editor") {
		t.Fatalf("expected test.disabled-editor to be enabled after SyncEnabledStates")
	}
	if h.IsEnabled("test.unregistered") {
		t.Fatalf("expected unregistered external plugin to remain disabled after SyncEnabledStates")
	}
}

func TestThumbnailContextCancellation(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "slow-thumb")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"test.slow-thumb","name":"SlowThumb","version":"1.0.0","main":"index.js","hooks":["thumbnail"],"extensions":["xyz"]}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	code := `export function thumbnail() { let i = 0; while (true) { i++; } }`
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHost(dir)
	h.timeout = 5 * time.Second
	h.SetEnabled("test.slow-thumb", true)

	preCanceled, preCancel := context.WithCancel(context.Background())
	preCancel()
	if _, err := h.ThumbnailContext(preCanceled, "/tmp/a.xyz", "xyz", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled for pre-cancelled context, got %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := h.ThumbnailContext(ctx, "/tmp/a.xyz", "xyz", "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("expected quick cancellation, took %v", elapsed)
	}
}

func TestScanRootPrefersNewerVersionAndFreshBuild(t *testing.T) {
	localRoot := t.TempDir()
	baseRoot := t.TempDir()
	writePlugin := func(root, id, version string, mtime time.Time) string {
		t.Helper()
		dir := filepath.Join(root, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		manifestPath := filepath.Join(dir, "plugin.json")
		manifest := `{"id":"` + id + `","name":"` + id + `","version":"` + version + `","kind":"preview","native":"image","extensions":["png"]}`
		if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(manifestPath, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	older := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-1 * time.Minute)
	localNewerVer := writePlugin(localRoot, "test.local-newer-ver", "2.0.0", older)
	writePlugin(baseRoot, "test.local-newer-ver", "1.1.0", newer)

	writePlugin(localRoot, "test.base-newer-ver", "1.0.0", newer)
	baseNewerVer := writePlugin(baseRoot, "test.base-newer-ver", "2.1.0", older)

	localFresher := writePlugin(localRoot, "test.same-ver-fresh", "2.0.0", newer)
	writePlugin(baseRoot, "test.same-ver-fresh", "2.0.0", older)

	h := NewHost(baseRoot)
	h.SetLocalDirs(localRoot)

	if p, ok := h.Get("test.local-newer-ver"); !ok || p.Dir != localNewerVer || p.Manifest.Version != "2.0.0" {
		t.Fatalf("local newer version overwritten: ok=%v p=%+v", ok, p)
	}
	if p, ok := h.Get("test.base-newer-ver"); !ok || p.Dir != baseNewerVer || p.Manifest.Version != "2.1.0" {
		t.Fatalf("base newer version not chosen: ok=%v p=%+v", ok, p)
	}
	if p, ok := h.Get("test.same-ver-fresh"); !ok || p.Dir != localFresher {
		t.Fatalf("fresher same-version local build overwritten: ok=%v p=%+v", ok, p)
	}
}
