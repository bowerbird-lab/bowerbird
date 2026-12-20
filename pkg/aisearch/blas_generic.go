package aisearch

import (
	"runtime"
	"sync"
)

func matmulNT(c, a, b []float32, m, n, k int) {
	if sgemmAccel(c, a, b, m, n, k, false, true) {
		return
	}
	matmulNTGeneric(c, a, b, m, n, k)
}

func matmulNN(c, a, b []float32, m, n, k int) {
	if sgemmAccel(c, a, b, m, n, k, false, false) {
		return
	}
	matmulNNGeneric(c, a, b, m, n, k)
}

func matmulNTGeneric(c, a, b []float32, m, n, k int) {
	workers := runtime.GOMAXPROCS(0)
	if workers > m {
		workers = m
	}
	if workers < 1 {
		workers = 1
	}
	work := func(rowStart, rowEnd int) {
		for i := rowStart; i < rowEnd; i++ {
			aRow := a[i*k : i*k+k]
			cRow := c[i*n : i*n+n]
			for j := 0; j < n; j++ {
				bRow := b[j*k : j*k+k]
				var sum0, sum1, sum2, sum3 float32
				p := 0
				limit := k - 3
				for ; p < limit; p += 4 {
					sum0 += aRow[p] * bRow[p]
					sum1 += aRow[p+1] * bRow[p+1]
					sum2 += aRow[p+2] * bRow[p+2]
					sum3 += aRow[p+3] * bRow[p+3]
				}
				sum := (sum0 + sum1) + (sum2 + sum3)
				for ; p < k; p++ {
					sum += aRow[p] * bRow[p]
				}
				cRow[j] = sum
			}
		}
	}
	if workers == 1 || m*n*k < 131072 {
		work(0, m)
		return
	}
	var wg sync.WaitGroup
	rowsPer := (m + workers - 1) / workers
	for w := 0; w < workers; w++ {
		start := w * rowsPer
		if start >= m {
			break
		}
		end := start + rowsPer
		if end > m {
			end = m
		}
		wg.Add(1)
		go func(s, e int) {
			defer wg.Done()
			work(s, e)
		}(start, end)
	}
	wg.Wait()
}

func matmulNNGeneric(c, a, b []float32, m, n, k int) {
	clear(c[:m*n])
	for i := 0; i < m; i++ {
		cRow := c[i*n : i*n+n]
		aRow := a[i*k : i*k+k]
		for p := 0; p < k; p++ {
			av := aRow[p]
			if av == 0 {
				continue
			}
			bRow := b[p*n : p*n+n]
			for j := 0; j < n; j++ {
				cRow[j] += av * bRow[j]
			}
		}
	}
}
