//go:build darwin && (arm64 || amd64)

package aisearch

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	cblasRowMajor = 101
	cblasNoTrans  = 111
	cblasTrans    = 112
)

var (
	accelOnce  sync.Once
	accelReady bool
	cblasSGEMM func(
		order int32,
		transA int32,
		transB int32,
		m int32,
		n int32,
		k int32,
		alpha float32,
		a uintptr,
		lda int32,
		b uintptr,
		ldb int32,
		beta float32,
		c uintptr,
		ldc int32,
	)
)

// Uses macOS Accelerate.framework cblas_sgemm via purego without CGO to leverage AMX/NEON.
func initAccelerate() {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Accelerate.framework/Accelerate", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	sym, err := purego.Dlsym(lib, "cblas_sgemm")
	if err != nil || sym == 0 {
		return
	}
	purego.RegisterFunc(&cblasSGEMM, sym)
	accelReady = true
}

func sgemmAccel(c, a, b []float32, m, n, k int, transA, transB bool) bool {
	if m == 0 || n == 0 || k == 0 {
		return true
	}
	accelOnce.Do(initAccelerate)
	if !accelReady {
		return false
	}
	ta := int32(cblasNoTrans)
	lda := int32(k)
	if transA {
		ta = cblasTrans
		lda = int32(m)
	}
	tb := int32(cblasNoTrans)
	ldb := int32(n)
	if transB {
		tb = cblasTrans
		ldb = int32(k)
	}
	cblasSGEMM(
		cblasRowMajor,
		ta,
		tb,
		int32(m),
		int32(n),
		int32(k),
		1.0,
		uintptr(unsafe.Pointer(&a[0])),
		lda,
		uintptr(unsafe.Pointer(&b[0])),
		ldb,
		0.0,
		uintptr(unsafe.Pointer(&c[0])),
		int32(n),
	)
	return true
}
