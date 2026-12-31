//go:build wasip1 && wasm

package wasmplugin

import "encoding/json"

func StorageGet(key string) (string, bool, error) {
	res, err := CallHost("storage.get", map[string]any{"key": key})
	if err != nil {
		return "", false, err
	}
	if res == nil {
		return "", false, nil
	}
	s, ok := res.(string)
	return s, ok, nil
}

func StorageSet(key, value string) error {
	_, err := CallHost("storage.set", map[string]any{
		"key":   key,
		"value": value,
	})
	return err
}

func StorageRemove(key string) error {
	_, err := CallHost("storage.remove", map[string]any{"key": key})
	return err
}

func StorageKeys(prefix string) ([]string, error) {
	args := map[string]any{}
	if prefix != "" {
		args["prefix"] = prefix
	}
	res, err := CallHost("storage.keys", args)
	if err != nil {
		return nil, err
	}
	raw, _ := res.([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func StorageGetAll(prefix string) (map[string]string, error) {
	args := map[string]any{}
	if prefix != "" {
		args["prefix"] = prefix
	}
	res, err := CallHost("storage.getAll", args)
	if err != nil {
		return nil, err
	}
	m, _ := res.(map[string]any)
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out, nil
}

func StorageSetMany(entries map[string]string) error {
	if len(entries) == 0 {
		return nil
	}
	raw := make(map[string]any, len(entries))
	for k, v := range entries {
		raw[k] = v
	}
	_, err := CallHost("storage.setMany", map[string]any{"entries": raw})
	return err
}

func StorageClear(prefix string) error {
	args := map[string]any{}
	if prefix != "" {
		args["prefix"] = prefix
	}
	_, err := CallHost("storage.clear", args)
	return err
}

func StorageGetJSON[T any](key string) (T, bool, error) {
	var zero T
	raw, ok, err := StorageGet(key)
	if err != nil || !ok || raw == "" {
		return zero, false, err
	}
	var out T
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return zero, false, err
	}
	return out, true, nil
}

func StorageSetJSON[T any](key string, value T) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return StorageSet(key, string(encoded))
}
