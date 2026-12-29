package nsapp

import (
	appui "bowerbird/pkg/ui"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"bowerbird/core"
	"bowerbird/internal/plugin"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func isNativePluginTab(tab pluginWindowTab) bool {
	return strings.TrimSpace(tab.Entry.NativeEntry) != "" && !strings.EqualFold(strings.TrimSpace(tab.Entry.Mode), "webview")
}

func renderNativePluginWindowPane(cx *nsgocore.Scope, host *Host, pl *plugin.Plugin, tab pluginWindowTab) nsgocore.Node {
	if tab.Entry.GPU {
		item := tab.Item
		if host != nil && host.svc != nil && item.ID != "" {
			if loaded, err := host.svc.GetItem(item.ID); err == nil && loaded != nil {
				item = *loaded
			}
		}
		return renderNativePluginSurface(cx, host, nil, pl, tab.Entry, item, "plugin-window-native-gpu")
	}
	colors := ui.ColorsOf(cx)
	statusText := nsgocore.NewSignal(cx, "")
	var postUI func(func())
	if host != nil {
		postUI = host.Post
	}
	var sessMu sync.RWMutex
	var sessRef *plugin.NativeSession

	uiHost := newPluginUIHost(cx, postUI, func(actionID string, value any) {
		sessMu.RLock()
		s := sessRef
		sessMu.RUnlock()
		dispatchPluginUIAction(s, actionID, value)
	})

	storagePath := ""
	if host != nil && host.userDataDir != "" && pl != nil {
		storagePath = filepath.Join(host.userDataDir, "plugin-storage", pl.Manifest.ID+".json")
	}
	storage := newPluginNativeStorage(storagePath)

	item := tab.Item
	if host != nil && host.svc != nil && item.ID != "" {
		if loaded, err := host.svc.GetItem(item.ID); err == nil && loaded != nil {
			item = *loaded
		}
	}
	thumbPath := ItemImagePath(item)
	if item.HasThumbnail && item.ItemPath != "" {
		thumbPath = core.ResolveThumbnailPath(item.ItemPath)
	}

	if host != nil && host.pluginHost != nil && pl != nil {
		sess, err := host.pluginHost.StartNativeSession(plugin.NativeSessionOptions{
			Plugin:    pl,
			Entry:     tab.Entry.NativeEntry,
			Item:      item,
			ThumbPath: thumbPath,
			Bindings: func(rt *moejs.Runtime, loop *eventloop.Loop) (map[string]any, error) {
				return map[string]any{
					"ui": uiHost.installBinding(rt),
					"assets": map[string]any{
						"save": nativeAssetSaveFunc(rt, loop, host, pl, item),
					},
					"storage": storage.installBinding(rt, loop),
				}, nil
			},
			OnStatus: func(text string) {
				uiHost.postUI(func() {
					statusText.Set(text)
				})
			},
			OnError: func(err error) {
				if err != nil {
					msg := err.Error()
					uiHost.postUI(func() {
						statusText.Set(msg)
					})
				}
			},
		})
		if err != nil {
			statusText.Set(err.Error())
		} else {
			sessMu.Lock()
			sessRef = sess
			sessMu.Unlock()
			cx.Cleanup(func() {
				sess.Close()
			})
		}
	}

	return nsgocore.View{
		TestID: "plugin-window-native",
		Style: ui.FillRest.Merge(nsgocore.Style{
			Position:   nsgocore.Relative,
			Background: colors.Background(),
		}),
		Children: []nsgocore.Node{
			uiHost.RenderWindow(cx),
			nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
				if uiHost.HasContent() {
					return nil
				}
				msg := strings.TrimSpace(statusText.Get())
				if msg == "" {
					return nil
				}
				return nsgocore.View{
					Style: nsgocore.Style{
						Position:       nsgocore.Absolute,
						Left:           nsgocore.Pt(0),
						Top:            nsgocore.Pt(0),
						Right:          nsgocore.Pt(0),
						Bottom:         nsgocore.Pt(0),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					Children: []nsgocore.Node{
						appui.Text(msg, 13, ui.Medium, colors.Muted),
					},
				}
			}),
		},
	}
}

func nativeAssetSaveFunc(rt *moejs.Runtime, loop *eventloop.Loop, host *Host, pl *plugin.Plugin, selected core.Item) moejs.NativeFunc {
	return moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := loop.NewPromise()
		canWrite := false
		if pl != nil {
			for _, perm := range pl.Manifest.Permissions.Assets {
				if strings.EqualFold(strings.TrimSpace(perm), "write") {
					canWrite = true
					break
				}
			}
		}
		if !canWrite {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("asset write permission denied")
			})
			return p, nil
		}
		if host == nil || host.svc == nil {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("service unavailable")
			})
			return p, nil
		}
		if len(args) == 0 || !args[0].IsObject() {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("save requires an options object")
			})
			return p, nil
		}

		reqObj := args[0]
		modeVal, _ := rt.Get(reqObj, "mode")
		filenameVal, _ := rt.Get(reqObj, "filename")
		promptVal, _ := rt.Get(reqObj, "prompt")
		noteVal, _ := rt.Get(reqObj, "note")
		bytesVal, _ := rt.Get(reqObj, "bytes")
		b64Val, _ := rt.Get(reqObj, "bodyBase64")

		mode := strings.ToLower(strings.TrimSpace(modeVal.String()))
		if modeVal.IsUndefined() || modeVal.IsNull() || mode == "" {
			mode = "create"
		}
		filename := filepath.Base(strings.TrimSpace(filenameVal.String()))
		if filenameVal.IsUndefined() || filenameVal.IsNull() || filename == "" || filename == "." || filename == ".." {
			filename = "plugin-output.bin"
		}
		prompt := ""
		if !promptVal.IsUndefined() && !promptVal.IsNull() {
			prompt = promptVal.String()
		}
		note := ""
		if !noteVal.IsUndefined() && !noteVal.IsNull() {
			note = noteVal.String()
		}

		var data []byte
		var decodeErr error
		if !bytesVal.IsUndefined() && !bytesVal.IsNull() {
			data, decodeErr = extractJSBytes(rt, bytesVal)
		} else if !b64Val.IsUndefined() && !b64Val.IsNull() {
			data, decodeErr = base64.StdEncoding.DecodeString(strings.TrimSpace(b64Val.String()))
		} else {
			decodeErr = errors.New("save requires bytes or bodyBase64")
		}
		if decodeErr != nil || len(data) == 0 {
			if decodeErr == nil {
				decodeErr = errors.New("empty asset bytes")
			}
			errCopy := decodeErr
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errCopy
			})
			return p, nil
		}
		if len(data) > maxPluginPreviewAssetBytes {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("asset too large")
			})
			return p, nil
		}

		go func() {
			var saved *core.Item
			var err error
			switch mode {
			case "create":
				saved, err = host.svc.SaveNewItemFromBytes(data, filename, core.ImportItemOptions{
					Prompt: prompt,
					Note:   note,
				})
			case "replace":
				if selected.ID == "" {
					err = errors.New("no selected asset")
				} else {
					ext := strings.TrimPrefix(filepath.Ext(filename), ".")
					saved, err = host.svc.ReplaceItemWithBackup(selected.ID, data, core.ReplaceItemOptions{
						Extension: ext,
						Prompt:    prompt,
						Note:      note,
					})
				}
			case "variant", "page":
				if selected.ID == "" {
					err = errors.New("no selected asset")
				} else {
					parentID := selected.ID
					if selected.VariantOf != "" {
						parentID = selected.VariantOf
					}
					saved, err = host.svc.SaveVariantFromBytes(parentID, data, filename, core.ImportItemOptions{
						Prompt: prompt,
						Note:   note,
					})
				}
			default:
				err = errors.New("unsupported save mode")
			}
			if err == nil {
				host.Post(func() {
					if ws := host.ensureMainWorkspace(); ws != nil {
						ws.RefreshAll()
					}
				})
			}
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				savedID := ""
				if saved != nil {
					savedID = saved.ID
				}
				return rt.FromGo(map[string]any{
					"ok": true,
					"id": savedID,
				})
			})
		}()
		return p, nil
	})
}

type pluginNativeStorage struct {
	mu   sync.Mutex
	path string
	data map[string]string
}

func newPluginNativeStorage(path string) *pluginNativeStorage {
	s := &pluginNativeStorage{
		path: path,
		data: make(map[string]string),
	}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(raw, &s.data)
		}
	}
	return s
}

func (s *pluginNativeStorage) persistLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *pluginNativeStorage) installBinding(rt *moejs.Runtime, loop *eventloop.Loop) map[string]any {
	getFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := loop.NewPromise()
		key := strings.TrimSpace(moejs.Arg(args, 0).String())
		s.mu.Lock()
		val, ok := s.data[key]
		s.mu.Unlock()
		settle(func(*moejs.Runtime) (moejs.Value, error) {
			if !ok {
				return moejs.Null(), nil
			}
			return moejs.String(val), nil
		})
		return p, nil
	})

	setFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := loop.NewPromise()
		key := strings.TrimSpace(moejs.Arg(args, 0).String())
		val := moejs.Arg(args, 1).String()
		go func() {
			s.mu.Lock()
			s.data[key] = val
			err := s.persistLocked()
			s.mu.Unlock()
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				return moejs.Undefined(), nil
			})
		}()
		return p, nil
	})

	removeFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := loop.NewPromise()
		key := strings.TrimSpace(moejs.Arg(args, 0).String())
		go func() {
			s.mu.Lock()
			delete(s.data, key)
			err := s.persistLocked()
			s.mu.Unlock()
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				return moejs.Undefined(), nil
			})
		}()
		return p, nil
	})

	return map[string]any{
		"get":    getFn,
		"set":    setFn,
		"remove": removeFn,
	}
}
