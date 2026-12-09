package applogic

import (
	"fmt"
	"testing"

	"bowerbird/core"
)

func BenchmarkApplyVariantGrouping30k(b *testing.B) {
	items := make([]core.Item, 30000)
	for i := range items {
		items[i] = core.Item{
			ID:   fmt.Sprintf("item-%06d", i),
			Size: 1024,
		}
	}
	b.Run("no_variants", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			out, sz := ApplyVariantGrouping(items, nil, "")
			if len(out) != 30000 || sz != 30000*1024 {
				b.Fatalf("unexpected %d %d", len(out), sz)
			}
		}
	})
}
