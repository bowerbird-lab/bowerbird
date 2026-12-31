//go:build wasip1 && wasm

package main

import "math"

type vec3 struct {
	x, y, z float64
}

func (a vec3) sub(b vec3) vec3 { return vec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec3) add(b vec3) vec3 { return vec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec3) mul(s float64) vec3 {
	return vec3{a.x * s, a.y * s, a.z * s}
}
func (a vec3) dot(b vec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a vec3) cross(b vec3) vec3 {
	return vec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func (a vec3) norm() vec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return vec3{}
	}
	return vec3{a.x / l, a.y / l, a.z / l}
}

type nodePose struct {
	pos   [3]float64
	rotX  float64
	rotY  float64
	rotZ  float64
	scale float64
}

func screenToRay(px, py, vw, vh float64, camPos, camTarget [3]float64, fovDeg float64) (vec3, vec3) {
	if vw < 1 {
		vw = 1
	}
	if vh < 1 {
		vh = 1
	}
	eye := vec3{camPos[0], camPos[1], camPos[2]}
	tgt := vec3{camTarget[0], camTarget[1], camTarget[2]}
	forward := tgt.sub(eye).norm()
	upWorld := vec3{0, 1, 0}
	right := forward.cross(upWorld).norm()
	up := right.cross(forward).norm()

	aspect := vw / vh
	halfH := math.Tan(fovDeg * math.Pi / 360.0)
	halfW := halfH * aspect

	ndcX := (px/vw)*2.0 - 1.0
	ndcY := 1.0 - (py/vh)*2.0

	dir := forward.add(right.mul(ndcX * halfW)).add(up.mul(ndcY * halfH)).norm()
	return eye, dir
}

func worldToLocal(p vec3, pose nodePose) vec3 {
	d := p.sub(vec3{pose.pos[0], pose.pos[1], pose.pos[2]})
	sc := pose.scale
	if sc <= 1e-6 {
		sc = 1
	}
	cy, sy := math.Cos(pose.rotY), math.Sin(pose.rotY)
	cx, sx := math.Cos(pose.rotX), math.Sin(pose.rotX)
	cz, sz := math.Cos(pose.rotZ), math.Sin(pose.rotZ)

	r00 := cy*cz + sy*sx*sz
	r01 := -cy*sz + sy*sx*cz
	r02 := sy * cx
	r10 := cx * sz
	r11 := cx * cz
	r12 := -sx
	r20 := -sy*cz + cy*sx*sz
	r21 := sy*sz + cy*sx*cz
	r22 := cy * cx

	return vec3{
		(r00*d.x + r10*d.y + r20*d.z) / sc,
		(r01*d.x + r11*d.y + r21*d.z) / sc,
		(r02*d.x + r12*d.y + r22*d.z) / sc,
	}
}

func worldDirToLocal(d vec3, pose nodePose) vec3 {
	sc := pose.scale
	if sc <= 1e-6 {
		sc = 1
	}
	cy, sy := math.Cos(pose.rotY), math.Sin(pose.rotY)
	cx, sx := math.Cos(pose.rotX), math.Sin(pose.rotX)
	cz, sz := math.Cos(pose.rotZ), math.Sin(pose.rotZ)

	r00 := cy*cz + sy*sx*sz
	r01 := -cy*sz + sy*sx*cz
	r02 := sy * cx
	r10 := cx * sz
	r11 := cx * cz
	r12 := -sx
	r20 := -sy*cz + cy*sx*sz
	r21 := sy*sz + cy*sx*cz
	r22 := cy * cx

	return vec3{
		(r00*d.x + r10*d.y + r20*d.z) / sc,
		(r01*d.x + r11*d.y + r21*d.z) / sc,
		(r02*d.x + r12*d.y + r22*d.z) / sc,
	}
}

func intersectCaseOBB(rayOrig, rayDir vec3, pose nodePose) (float64, bool) {
	lo := worldToLocal(rayOrig, pose)
	ld := worldDirToLocal(rayDir, pose)
	minB := [3]float64{-float64(caseHalfW), -float64(caseHalfH), -float64(caseHalfD)}
	maxB := [3]float64{float64(caseHalfW), float64(caseHalfH), float64(frameFront)}
	orig := [3]float64{lo.x, lo.y, lo.z}
	dir := [3]float64{ld.x, ld.y, ld.z}

	tMin := 0.0
	tMax := 1e9
	for axis := 0; axis < 3; axis++ {
		if math.Abs(dir[axis]) < 1e-8 {
			if orig[axis] < minB[axis] || orig[axis] > maxB[axis] {
				return 0, false
			}
			continue
		}
		inv := 1.0 / dir[axis]
		t0 := (minB[axis] - orig[axis]) * inv
		t1 := (maxB[axis] - orig[axis]) * inv
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > tMin {
			tMin = t0
		}
		if t1 < tMax {
			tMax = t1
		}
		if tMin > tMax {
			return 0, false
		}
	}
	if tMin <= 0 {
		return tMax, tMax > 0
	}
	return tMin, true
}
