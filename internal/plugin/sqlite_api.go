package plugin

import (
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moejs"
	_ "modernc.org/sqlite/vec"
)

type sqlitePool struct {
	mu     sync.Mutex
	dbs    map[string]*sql.DB
	owners map[string]string
}

func newSQLitePool() *sqlitePool {
	return &sqlitePool{
		dbs:    make(map[string]*sql.DB),
		owners: make(map[string]string),
	}
}

func (p *sqlitePool) openFor(pluginID, dbPath string) (*sql.DB, error) {
	db, err := p.open(dbPath)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(pluginID) != "" {
		clean := filepath.Clean(dbPath)
		p.mu.Lock()
		p.owners[clean] = pluginID
		p.mu.Unlock()
	}
	return db, nil
}

func (p *sqlitePool) open(dbPath string) (*sql.DB, error) {
	clean := filepath.Clean(dbPath)
	p.mu.Lock()
	defer p.mu.Unlock()
	if existing, ok := p.dbs[clean]; ok {
		return existing, nil
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", clean)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(60 * time.Second)
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
		"PRAGMA cache_size=-4000",
	}
	for _, stmt := range pragmas {
		if _, err := db.Exec(stmt); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	p.dbs[clean] = db
	return db, nil
}

func (p *sqlitePool) shrinkAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	list := make([]*sql.DB, 0, len(p.dbs))
	for _, db := range p.dbs {
		if db != nil {
			list = append(list, db)
		}
	}
	p.mu.Unlock()
	for _, db := range list {
		_, _ = db.Exec("PRAGMA shrink_memory")
	}
}

func (p *sqlitePool) closePath(dbPath string) {
	clean := filepath.Clean(dbPath)
	p.mu.Lock()
	defer p.mu.Unlock()
	if db, ok := p.dbs[clean]; ok {
		_ = db.Close()
		delete(p.dbs, clean)
		delete(p.owners, clean)
	}
}

func (p *sqlitePool) closePlugin(pluginID string) int {
	if p == nil || strings.TrimSpace(pluginID) == "" {
		return 0
	}
	p.mu.Lock()
	var toClose []*sql.DB
	for k, db := range p.dbs {
		if p.owners[k] == pluginID {
			toClose = append(toClose, db)
			delete(p.dbs, k)
			delete(p.owners, k)
		}
	}
	p.mu.Unlock()
	for _, db := range toClose {
		_ = db.Close()
	}
	return len(toClose)
}

func (p *sqlitePool) dbsForPlugin(pluginID string) []string {
	if p == nil || strings.TrimSpace(pluginID) == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for k := range p.dbs {
		if p.owners[k] == pluginID {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (p *sqlitePool) closeAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, db := range p.dbs {
		_ = db.Close()
		delete(p.dbs, k)
		delete(p.owners, k)
	}
}

func sanitizePluginDBName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		name = "main.db"
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid sqlite database name %q", raw)
	}
	if !strings.HasSuffix(strings.ToLower(name), ".db") && !strings.HasSuffix(strings.ToLower(name), ".sqlite") {
		name += ".db"
	}
	return name, nil
}

func (h *Host) resolvePluginSQLitePath(pl *Plugin, name, scope string) (string, error) {
	if pl == nil || !pl.Manifest.Permissions.SQLite {
		return "", errors.New("sqlite permission denied")
	}
	cleanName, err := sanitizePluginDBName(name)
	if err != nil {
		return "", err
	}
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" {
		scope = "library"
	}
	if scope == "library" {
		if libPath := h.activeLibraryPath(); libPath != "" {
			return filepath.Join(libPath, ".bowerbird", "plugins", pl.Manifest.ID, cleanName), nil
		}
	}
	return filepath.Join(h.pluginDataDir(pl.Manifest.ID), cleanName), nil
}

func (h *Host) buildSQLiteBinding(rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil || !pl.Manifest.Permissions.SQLite {
		return nil
	}
	openFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		dbName := "main.db"
		scope := "library"
		if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
			if args[0].IsString() {
				dbName = args[0].String()
			} else if args[0].IsObject() {
				if raw, err := rt.ToGo(args[0]); err == nil {
					if m, ok := raw.(map[string]any); ok {
						if s, ok := m["name"].(string); ok && strings.TrimSpace(s) != "" {
							dbName = s
						}
						if sc, ok := m["scope"].(string); ok && strings.TrimSpace(sc) != "" {
							scope = sc
						}
					}
				}
			}
		}
		if len(args) > 1 && args[1].IsObject() {
			if raw, err := rt.ToGo(args[1]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					if sc, ok := m["scope"].(string); ok && strings.TrimSpace(sc) != "" {
						scope = sc
					}
				}
			}
		}
		dbPath, err := h.resolvePluginSQLitePath(pl, dbName, scope)
		if err != nil {
			return moejs.Undefined(), err
		}
		db, err := h.sqlitePool.openFor(pl.Manifest.ID, dbPath)
		if err != nil {
			return moejs.Undefined(), err
		}
		handle := buildSQLiteHandleObject(rt, db, dbPath)
		return rt.FromGo(handle)
	})

	float32ToBlob := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 {
			return rt.FromGo([]byte{})
		}
		vec, err := extractFloat32Slice(rt, args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(float32SliceToBytes(vec))
	})

	blobToFloat32 := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 {
			return rt.FromGo([]float64{})
		}
		b, err := extractJSBytesGeneric(rt, args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		floats := bytesToFloat64Slice(b)
		return rt.FromGo(floats)
	})

	return map[string]any{
		"open":          openFn,
		"float32ToBlob": float32ToBlob,
		"blobToFloat32": blobToFloat32,
	}
}

func buildSQLiteHandleObject(rt *moejs.Runtime, db *sql.DB, dbPath string) map[string]any {
	execFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 {
			return moejs.Undefined(), errors.New("sql is required")
		}
		query := args[0].String()
		var params []any
		if len(args) > 1 && !args[1].IsUndefined() && !args[1].IsNull() {
			var err error
			params, err = extractSQLParams(rt, args[1])
			if err != nil {
				return moejs.Undefined(), err
			}
		}
		res, err := db.Exec(query, params...)
		if err != nil {
			return moejs.Undefined(), err
		}
		rowsAffected, _ := res.RowsAffected()
		lastInsertID, _ := res.LastInsertId()
		return rt.FromGo(map[string]any{
			"rowsAffected": rowsAffected,
			"lastInsertId": lastInsertID,
		})
	})

	queryFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 {
			return moejs.Undefined(), errors.New("sql is required")
		}
		query := args[0].String()
		var params []any
		if len(args) > 1 && !args[1].IsUndefined() && !args[1].IsNull() {
			var err error
			params, err = extractSQLParams(rt, args[1])
			if err != nil {
				return moejs.Undefined(), err
			}
		}
		rows, err := db.Query(query, params...)
		if err != nil {
			return moejs.Undefined(), err
		}
		defer rows.Close()
		out, err := scanSQLRows(rows)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(out)
	})

	queryOneFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 {
			return moejs.Undefined(), errors.New("sql is required")
		}
		query := args[0].String()
		var params []any
		if len(args) > 1 && !args[1].IsUndefined() && !args[1].IsNull() {
			var err error
			params, err = extractSQLParams(rt, args[1])
			if err != nil {
				return moejs.Undefined(), err
			}
		}
		rows, err := db.Query(query, params...)
		if err != nil {
			return moejs.Undefined(), err
		}
		defer rows.Close()
		out, err := scanSQLRows(rows)
		if err != nil {
			return moejs.Undefined(), err
		}
		if len(out) == 0 {
			return moejs.Null(), nil
		}
		return rt.FromGo(out[0])
	})

	batchFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || !args[0].IsObject() {
			return moejs.Undefined(), errors.New("batch requires an array of statements")
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		items, ok := raw.([]any)
		if !ok {
			return moejs.Undefined(), errors.New("batch requires an array of statements")
		}
		tx, err := db.Begin()
		if err != nil {
			return moejs.Undefined(), err
		}
		totalAffected := int64(0)
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				_ = tx.Rollback()
				return moejs.Undefined(), errors.New("each batch item must be an object with sql")
			}
			stmt, _ := m["sql"].(string)
			var params []any
			if rawParams, hasParams := m["params"]; hasParams && rawParams != nil {
				if list, ok := rawParams.([]any); ok {
					for _, p := range list {
						params = append(params, normalizeSQLParam(p))
					}
				}
			}
			res, err := tx.Exec(stmt, params...)
			if err != nil {
				_ = tx.Rollback()
				return moejs.Undefined(), err
			}
			if n, err := res.RowsAffected(); err == nil {
				totalAffected += n
			}
		}
		if err := tx.Commit(); err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(map[string]any{"rowsAffected": totalAffected})
	})

	pathFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		return moejs.String(dbPath), nil
	})

	return map[string]any{
		"exec":     execFn,
		"query":    queryFn,
		"queryOne": queryOneFn,
		"batch":    batchFn,
		"path":     pathFn,
	}
}

func extractSQLParams(rt *moejs.Runtime, val moejs.Value) ([]any, error) {
	raw, err := rt.ToGo(val)
	if err != nil {
		return nil, err
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, errors.New("sqlite params must be an array")
	}
	out := make([]any, len(list))
	for i, item := range list {
		out[i] = normalizeSQLParam(item)
	}
	return out, nil
}

func normalizeSQLParam(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return x
	case []float32:
		return float32SliceToBytes(x)
	case []float64:
		f32 := make([]float32, len(x))
		for i, n := range x {
			f32[i] = float32(n)
		}
		return float32SliceToBytes(f32)
	case bool:
		if x {
			return int64(1)
		}
		return int64(0)
	default:
		return x
	}
}

func scanSQLRows(rows *sql.Rows) ([]map[string]any, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0)
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			v := vals[i]
			if b, ok := v.([]byte); ok {
				cp := make([]byte, len(b))
				copy(cp, b)
				row[col] = cp
			} else {
				row[col] = v
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func float32SliceToBytes(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:(i+1)*4], math.Float32bits(v))
	}
	return buf
}

func bytesToFloat64Slice(b []byte) []float64 {
	n := len(b) / 4
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		bits := binary.LittleEndian.Uint32(b[i*4 : (i+1)*4])
		out[i] = float64(math.Float32frombits(bits))
	}
	return out
}

func extractFloat32Slice(rt *moejs.Runtime, v moejs.Value) ([]float32, error) {
	raw, err := rt.ToGo(v)
	if err != nil {
		return nil, err
	}
	switch x := raw.(type) {
	case []float32:
		return x, nil
	case []float64:
		out := make([]float32, len(x))
		for i, n := range x {
			out[i] = float32(n)
		}
		return out, nil
	case []any:
		out := make([]float32, len(x))
		for i, item := range x {
			switch n := item.(type) {
			case float64:
				out[i] = float32(n)
			case float32:
				out[i] = n
			case int64:
				out[i] = float32(n)
			case int:
				out[i] = float32(n)
			}
		}
		return out, nil
	default:
		return nil, errors.New("expected numeric array for float32 vector")
	}
}

func extractJSBytesGeneric(rt *moejs.Runtime, v moejs.Value) ([]byte, error) {
	raw, err := rt.ToGo(v)
	if err != nil {
		return nil, err
	}
	switch x := raw.(type) {
	case []byte:
		return x, nil
	case string:
		return []byte(x), nil
	case []any:
		out := make([]byte, len(x))
		for i, item := range x {
			switch n := item.(type) {
			case float64:
				out[i] = byte(n)
			case int64:
				out[i] = byte(n)
			case int:
				out[i] = byte(n)
			}
		}
		return out, nil
	default:
		return nil, errors.New("expected byte buffer or string")
	}
}
