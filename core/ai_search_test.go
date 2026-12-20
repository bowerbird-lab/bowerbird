package core

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bowerbird/pkg/aisearch"
)

func makeTestNormalizedVec(hotIdx int) []float32 {
	v := make([]float32, aisearch.EmbeddingDim)
	v[hotIdx] = 1.0
	return v
}

func makeBlendedNormalizedVec(a, b int, wa, wb float32) []float32 {
	v := make([]float32, aisearch.EmbeddingDim)
	v[a] = wa
	v[b] = wb
	norm := float32(math.Sqrt(float64(wa*wa + wb*wb)))
	v[a] /= norm
	v[b] /= norm
	return v
}

func TestSQLiteVecRoundTripAndKNN(t *testing.T) {
	libDir := t.TempDir()
	mgr := &LibraryManager{
		aiSearch: NewAISearchEngine(t.TempDir()),
	}
	if _, err := mgr.CreateLibrary(libDir, "vec-test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()

	vdb, err := mgr.ensureVectorDB()
	if err != nil {
		t.Fatalf("ensureVectorDB: %v", err)
	}
	vecPath := filepath.Join(mgr.activeLib.Path, libraryVectorsDBName)
	if _, err := os.Stat(vecPath); err != nil {
		t.Fatalf("expected separate vectors.db at %s: %v", vecPath, err)
	}
	var tableCount int
	if err := mgr.db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'item_embeddings_vec'").Scan(&tableCount); err != nil {
		t.Fatalf("check index.db tables: %v", err)
	}
	if tableCount != 0 {
		t.Fatalf("index.db should not contain item_embeddings_vec, found %d", tableCount)
	}
	if !isRescanBookkeepingFile("vectors.db") || !isRescanBookkeepingFile("vectors.db-wal") || !isRescanBookkeepingFile("vectors.db-shm") {
		t.Fatal("vectors.db files must be recognized as rescan bookkeeping files")
	}

	var vecVersion string
	if err := vdb.QueryRow("SELECT vec_version()").Scan(&vecVersion); err != nil {
		t.Fatalf("vec_version failed: %v", err)
	}
	if vecVersion == "" {
		t.Fatal("expected non-empty sqlite-vec version")
	}

	imgDir := t.TempDir()
	var items []Item
	colors := []color.RGBA{
		{R: 220, G: 40, B: 40, A: 255},
		{R: 40, G: 220, B: 40, A: 255},
		{R: 40, G: 40, B: 220, A: 255},
	}
	for idx, name := range []string{"red.png", "green.png", "blue.png"} {
		p := filepath.Join(imgDir, name)
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				img.Set(x, y, colors[idx])
			}
		}
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		_ = png.Encode(f, img)
		_ = f.Close()
		it, err := mgr.importSingleFile(p)
		if err != nil {
			t.Fatalf("import %s: %v", name, err)
		}
		items = append(items, *it)
	}

	v0 := makeTestNormalizedVec(0)
	v1 := makeBlendedNormalizedVec(0, 1, 0.8, 0.6)
	v2 := makeTestNormalizedVec(2)

	if err := upsertItemEmbedding(vdb, items[0].ID, aisearch.DefaultModelID, items[0].Hex, v0); err != nil {
		t.Fatalf("upsert v0: %v", err)
	}
	if err := upsertItemEmbedding(vdb, items[1].ID, aisearch.DefaultModelID, items[1].Hex, v1); err != nil {
		t.Fatalf("upsert v1: %v", err)
	}
	if err := upsertItemEmbedding(vdb, items[2].ID, aisearch.DefaultModelID, items[2].Hex, v2); err != nil {
		t.Fatalf("upsert v2: %v", err)
	}

	gotVec, ok := loadItemEmbedding(vdb, items[0].ID, aisearch.DefaultModelID)
	if !ok || len(gotVec) != aisearch.EmbeddingDim || math.Abs(float64(gotVec[0]-1.0)) > 1e-5 {
		t.Fatalf("loadItemEmbedding unexpected result: ok=%v len=%d", ok, len(gotVec))
	}

	indexed, total := mgr.aiIndexCounts()
	if indexed != 3 || total != 3 {
		t.Fatalf("aiIndexCounts = (%d, %d), want (3, 3)", indexed, total)
	}

	res, err := mgr.AISearchWorkspace(AISearchRequest{
		ReferenceItemID: items[0].ID,
		Limit:           10,
	})
	if err != nil {
		t.Fatalf("AISearchWorkspace: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("len(res.Items) = %d, want 2 (unrelated orthogonal item must be filtered out)", len(res.Items))
	}
	if res.Items[0].ID != items[0].ID || res.Items[1].ID != items[1].ID {
		t.Fatalf("unexpected ranking order: got [%s, %s], want [%s, %s]",
			res.Items[0].ID, res.Items[1].ID,
			items[0].ID, items[1].ID)
	}
	if res.Scores[items[0].ID] < 0.99 || res.Scores[items[1].ID] < 0.79 {
		t.Fatalf("unexpected scores: %+v", res.Scores)
	}
	if _, leaked := res.Scores[items[2].ID]; leaked {
		t.Fatalf("unrelated item %s should have been filtered out", items[2].ID)
	}

	strictRes, err := mgr.AISearchWorkspace(AISearchRequest{
		ReferenceItemID: items[0].ID,
		Limit:           10,
		Strictness:      AISearchStrictnessStrict,
		MinScore:        0.85,
	})
	if err != nil {
		t.Fatalf("AISearchWorkspace strict: %v", err)
	}
	if len(strictRes.Items) != 1 || strictRes.Items[0].ID != items[0].ID {
		t.Fatalf("strict minScore=0.85 expected only self match, got %d items", len(strictRes.Items))
	}

	if err := mgr.DeleteItem(items[2].ID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	indexed, total = mgr.aiIndexCounts()
	if indexed != 2 || total != 2 {
		t.Fatalf("after delete aiIndexCounts = (%d, %d), want (2, 2)", indexed, total)
	}

	if err := clearAllItemEmbeddings(vdb); err != nil {
		t.Fatalf("clearAllItemEmbeddings: %v", err)
	}
	indexed, _ = mgr.aiIndexCounts()
	if indexed != 0 {
		t.Fatalf("after clear indexed = %d, want 0", indexed)
	}
}

func TestSetAIModelDirPersistsAndResets(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	store, err := NewUserDataStore()
	if err != nil {
		t.Fatalf("NewUserDataStore: %v", err)
	}
	mgr := &LibraryManager{
		userData: store,
		aiSearch: NewAISearchEngine(store.GetAIModelDir()),
	}
	svc := NewService(mgr)

	st := svc.GetAISearchStatus()
	if st.CustomModelDir {
		t.Fatalf("expected default CustomModelDir=false, got true (%s)", st.ModelDir)
	}

	customDir := filepath.Join(t.TempDir(), "custom-bge")
	if err := svc.SetAIModelDir(customDir); err != nil {
		t.Fatalf("SetAIModelDir: %v", err)
	}
	st = svc.GetAISearchStatus()
	if !st.CustomModelDir || st.ModelDir != customDir {
		t.Fatalf("unexpected custom status: %+v", st)
	}

	reloadedStore, err := NewUserDataStore()
	if err != nil {
		t.Fatalf("reload UserDataStore: %v", err)
	}
	if got := reloadedStore.GetAIModelDir(); got != customDir {
		t.Fatalf("persisted AIModelDir = %q, want %q", got, customDir)
	}

	if err := svc.SetAIModelDir(""); err != nil {
		t.Fatalf("reset SetAIModelDir: %v", err)
	}
	st = svc.GetAISearchStatus()
	if st.CustomModelDir || st.ModelDir != DefaultAIModelDir() {
		t.Fatalf("expected reset to default dir, got %+v", st)
	}

	if err := svc.SetAIIndexConcurrency(4); err != nil {
		t.Fatalf("SetAIIndexConcurrency: %v", err)
	}
	st = svc.GetAISearchStatus()
	if st.IndexConcurrency != min(4, MaxAIIndexConcurrency()) || st.EffectiveIndexConcurrency != min(4, MaxAIIndexConcurrency()) {
		t.Fatalf("unexpected concurrency status: %+v", st)
	}
	reloaded2, err := NewUserDataStore()
	if err != nil {
		t.Fatalf("reload2 UserDataStore: %v", err)
	}
	if got := reloaded2.GetAIIndexConcurrency(); got != min(4, MaxAIIndexConcurrency()) {
		t.Fatalf("persisted AIIndexConcurrency = %d, want %d", got, min(4, MaxAIIndexConcurrency()))
	}
	if err := svc.SetAIIndexConcurrency(0); err != nil {
		t.Fatalf("reset SetAIIndexConcurrency: %v", err)
	}
	if got := svc.GetAISearchStatus().EffectiveIndexConcurrency; got != DefaultAIIndexConcurrency() {
		t.Fatalf("auto effective concurrency = %d, want %d", got, DefaultAIIndexConcurrency())
	}
}

type mockDimEmbedder struct {
	id  string
	dim int
}

func (m *mockDimEmbedder) ModelID() string { return m.id }
func (m *mockDimEmbedder) Dim() int        { return m.dim }
func (m *mockDimEmbedder) Close() error    { return nil }

func (m *mockDimEmbedder) makeVec(slot int) []float32 {
	v := make([]float32, m.dim)
	v[slot%m.dim] = 1.0
	return v
}

func (m *mockDimEmbedder) EncodeImage(_ image.Image) ([]float32, error) { return m.makeVec(0), nil }
func (m *mockDimEmbedder) EncodeImageFile(p string) ([]float32, error) {
	if filepath.Base(p) == "thumbnail.png" {
		return m.makeVec(1), nil
	}
	return m.makeVec(0), nil
}
func (m *mockDimEmbedder) EncodeText(_ string) ([]float32, error) { return m.makeVec(1), nil }
func (m *mockDimEmbedder) EncodeComposed(_ image.Image, _ string) ([]float32, error) {
	return m.makeVec(1), nil
}
func (m *mockDimEmbedder) EncodeComposedFile(_, _ string) ([]float32, error) {
	return m.makeVec(1), nil
}

func TestSingleActiveModelMismatchAndCrossDimRebuild(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	libDir := t.TempDir()
	engine := NewAISearchEngine(t.TempDir())
	mgr := &LibraryManager{aiSearch: engine}
	if _, err := mgr.CreateLibrary(libDir, "multi-model-test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()
	svc := NewService(mgr)

	imgDir := t.TempDir()
	var imported []Item
	for idx, name := range []string{"one.png", "two.png"} {
		p := filepath.Join(imgDir, name)
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		img.Set(0, 0, color.RGBA{R: uint8(50 + idx*100), G: 80, B: 120, A: 255})
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		_ = png.Encode(f, img)
		_ = f.Close()
		it, err := mgr.importSingleFile(p)
		if err != nil {
			t.Fatalf("import %s: %v", name, err)
		}
		imported = append(imported, *it)
	}

	vdb, err := mgr.ensureVectorDBForModel(aisearch.DefaultModelID, 512)
	if err != nil {
		t.Fatalf("ensureVectorDBForModel: %v", err)
	}
	for i, it := range imported {
		if err := upsertItemEmbedding(vdb, it.ID, aisearch.DefaultModelID, it.Hex, makeTestNormalizedVec(i)); err != nil {
			t.Fatalf("upsert 512d: %v", err)
		}
	}

	st := svc.GetAISearchStatus()
	if st.IndexModelMismatch || st.IndexModelID != aisearch.DefaultModelID || st.IndexModelDim != 512 {
		t.Fatalf("expected clean 512d binding, got %+v", st)
	}

	engine.SetModelForTest(&mockDimEmbedder{id: "mock/multilingual-768", dim: 768})
	st = svc.GetAISearchStatus()
	if !st.IndexModelMismatch || st.IndexModelID != aisearch.DefaultModelID || st.ModelID != "mock/multilingual-768" {
		t.Fatalf("expected model mismatch after switching model, got %+v", st)
	}

	if _, err := svc.AISearchWorkspace(AISearchRequest{Text: "hello"}); !errors.Is(err, ErrAIModelIndexMismatch) {
		t.Fatalf("AISearchWorkspace expected ErrAIModelIndexMismatch, got %v", err)
	}
	if err := svc.StartLibraryAIIndex(); !errors.Is(err, ErrAIModelIndexMismatch) {
		t.Fatalf("StartLibraryAIIndex expected ErrAIModelIndexMismatch, got %v", err)
	}

	if err := svc.RebuildLibraryAIIndex(); err != nil {
		t.Fatalf("RebuildLibraryAIIndex: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cur := svc.GetAISearchStatus()
		if !cur.Indexing && cur.IndexedCount == 2 && !cur.IndexModelMismatch {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	st = svc.GetAISearchStatus()
	if st.IndexModelMismatch || st.IndexModelID != "mock/multilingual-768" || st.IndexModelDim != 768 || st.IndexedCount != 2 {
		t.Fatalf("expected rebuilt 768d index, got %+v", st)
	}
	res, err := svc.AISearchWorkspace(AISearchRequest{Text: "hello"})
	if err != nil {
		t.Fatalf("AISearchWorkspace after rebuild: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("expected 2 results after 768d rebuild, got %d", len(res.Items))
	}
}
