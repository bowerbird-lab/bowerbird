package gallery

import nsgocore "github.com/nsgo-dev/nsgo/core"

func eagerEach[T comparable, K comparable](
	cx *nsgocore.Scope,
	items func() []T,
	key func(T) K,
	row func(cx *nsgocore.Scope, item func() T) nsgocore.Node,
) nsgocore.Node {
	container := nsgocore.NewElementOf(cx, nsgocore.ElementRegion)
	type entry struct {
		scope       *nsgocore.Scope
		elem        *nsgocore.Element
		item        *nsgocore.Signal[T]
		gen         uint64
		inContainer bool
	}
	rows := make(map[K]*entry)
	var extra []*entry
	var prevOrder []*entry
	var gen uint64

	reconcile := func(list []T) {
		cx.Run(func() {
			if cx.Disposed() {
				return
			}
			gen++
			if len(list) == 0 {
				for _, r := range rows {
					r.scope.Dispose()
				}
				if len(rows) > 64 {
					rows = make(map[K]*entry)
				} else {
					clear(rows)
				}
				for _, r := range extra {
					r.scope.Dispose()
				}
				extra = nil
				prevOrder = nil
				return
			}

			var nextExtra []*entry
			ordered := make([]*entry, 0, len(list))
			unique := 0
			for _, it := range list {
				k := key(it)
				r, exists := rows[k]
				if exists && r.gen != gen {
					r.gen = gen
					unique++
					r.item.Set(it)
				} else {
					dup := exists
					rowScope := cx.Child()
					r = &entry{scope: rowScope, gen: gen}
					rowScope.Run(func() {
						r.item = nsgocore.NewSignal(rowScope, it)
						r.elem = nsgocore.NewElementOf(rowScope, nsgocore.ElementRegion)
						r.elem.Mount(row(rowScope, r.item.Get))
					})
					if dup {
						nextExtra = append(nextExtra, r)
					} else {
						rows[k] = r
						unique++
					}
				}
				ordered = append(ordered, r)
			}

			if len(rows) > unique {
				for k, r := range rows {
					if r.gen != gen {
						delete(rows, k)
						r.scope.Dispose()
					}
				}
			}
			for _, r := range extra {
				r.scope.Dispose()
			}
			extra = nextExtra

			kept := make([]*entry, 0, len(prevOrder))
			for _, r := range prevOrder {
				if r.gen == gen && r.inContainer {
					kept = append(kept, r)
				}
			}

			var moved map[*entry]bool
			k := len(kept) - 1
			var next *nsgocore.Element
			for i := len(ordered) - 1; i >= 0; i-- {
				for k >= 0 && moved[kept[k]] {
					k--
				}
				cur := ordered[i]
				if k >= 0 && cur == kept[k] {
					k--
					next = cur.elem
					continue
				}
				container.Insert(cur.elem, next)
				if cur.inContainer {
					if moved == nil {
						moved = make(map[*entry]bool)
					}
					moved[cur] = true
				}
				cur.inContainer = true
				next = cur.elem
			}
			prevOrder = ordered
		})
	}

	return nsgocore.Group{
		container,
		nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
			reconcile(items())
			return nil
		}),
	}
}

type pooledSlot[T comparable] struct {
	active bool
	item   T
}

func pooledEach[T comparable, K comparable](
	cx *nsgocore.Scope,
	items func() []T,
	key func(T) K,
	maxPool int,
	row func(cx *nsgocore.Scope, slot func() pooledSlot[T]) nsgocore.Node,
) nsgocore.Node {
	if maxPool <= 0 {
		maxPool = 96
	}
	container := nsgocore.NewElementOf(cx, nsgocore.ElementRegion)
	type entry struct {
		scope  *nsgocore.Scope
		elem   *nsgocore.Element
		slot   *nsgocore.Signal[pooledSlot[T]]
		gen    uint64
		active bool
	}
	byKey := make(map[K]*entry, min(maxPool, 64))
	var free []*entry
	var gen uint64

	reconcile := func(list []T) {
		cx.Run(func() {
			if cx.Disposed() {
				return
			}
			gen++
			if len(list) == 0 {
				for _, e := range byKey {
					e.scope.Dispose()
				}
				if len(byKey) > 64 {
					byKey = make(map[K]*entry, 64)
				} else {
					clear(byKey)
				}
				for _, e := range free {
					e.scope.Dispose()
				}
				free = nil
				return
			}

			var newItems []T
			for _, it := range list {
				k := key(it)
				if e, ok := byKey[k]; ok {
					if e.gen != gen {
						e.gen = gen
						e.active = true
						e.slot.Set(pooledSlot[T]{active: true, item: it})
					}
					continue
				}
				newItems = append(newItems, it)
			}

			for k, e := range byKey {
				if e.gen != gen {
					delete(byKey, k)
					free = append(free, e)
				}
			}

			for _, it := range newItems {
				k := key(it)
				var e *entry
				if n := len(free); n > 0 {
					e = free[n-1]
					free[n-1] = nil
					free = free[:n-1]
					e.gen = gen
					e.active = true
					e.slot.Set(pooledSlot[T]{active: true, item: it})
				} else {
					rowScope := cx.Child()
					e = &entry{scope: rowScope, gen: gen, active: true}
					rowScope.Run(func() {
						e.slot = nsgocore.NewSignal(rowScope, pooledSlot[T]{active: true, item: it})
						e.elem = nsgocore.NewElementOf(rowScope, nsgocore.ElementRegion)
						e.elem.Mount(row(rowScope, e.slot.Get))
					})
					container.Insert(e.elem, nil)
				}
				byKey[k] = e
			}

			keepFree := max(0, maxPool-len(byKey))
			if len(free) > keepFree {
				for i := keepFree; i < len(free); i++ {
					free[i].scope.Dispose()
					free[i] = nil
				}
				free = free[:keepFree]
			}
			for _, e := range free {
				if e.active {
					e.active = false
					e.slot.Set(pooledSlot[T]{active: false})
				}
			}
		})
	}

	return nsgocore.Group{
		container,
		nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
			reconcile(items())
			return nil
		}),
	}
}
