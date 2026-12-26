package core

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func buildTestTwoLayerPSD() []byte {
	var buf bytes.Buffer
	writeU16 := func(b *bytes.Buffer, v uint16) { _ = binary.Write(b, binary.BigEndian, v) }
	writeU32 := func(b *bytes.Buffer, v uint32) { _ = binary.Write(b, binary.BigEndian, v) }
	writeI32 := func(b *bytes.Buffer, v int32) { _ = binary.Write(b, binary.BigEndian, v) }

	buf.WriteString("8BPS")
	writeU16(&buf, 1)
	buf.Write(make([]byte, 6))
	writeU16(&buf, 4)
	writeU32(&buf, 2)
	writeU32(&buf, 2)
	writeU16(&buf, 8)
	writeU16(&buf, 3)

	writeU32(&buf, 0)
	writeU32(&buf, 0)

	type layerSpec struct {
		name    string
		r, g, b uint8
		a       uint8
		opacity uint8
	}
	specs := []layerSpec{
		{name: "Background", r: 255, g: 0, b: 0, a: 255, opacity: 255},
		{name: "Overlay", r: 0, g: 0, b: 255, a: 255, opacity: 128},
	}

	var layerInfo bytes.Buffer
	writeU16(&layerInfo, uint16(len(specs)))

	chanSize := uint32(2 + 4)
	for _, sp := range specs {
		writeI32(&layerInfo, 0)
		writeI32(&layerInfo, 0)
		writeI32(&layerInfo, 2)
		writeI32(&layerInfo, 2)
		writeU16(&layerInfo, 4)
		for _, cid := range []int16{-1, 0, 1, 2} {
			writeU16(&layerInfo, uint16(cid))
			writeU32(&layerInfo, chanSize)
		}
		layerInfo.WriteString("8BIM")
		layerInfo.WriteString("norm")
		layerInfo.WriteByte(sp.opacity)
		layerInfo.WriteByte(0)
		layerInfo.WriteByte(0)
		layerInfo.WriteByte(0)

		var extra bytes.Buffer
		writeU32(&extra, 0)
		writeU32(&extra, 0)
		extra.WriteByte(byte(len(sp.name)))
		extra.WriteString(sp.name)
		padded := ((1 + len(sp.name) + 3) / 4) * 4
		for pad := 1 + len(sp.name); pad < padded; pad++ {
			extra.WriteByte(0)
		}
		writeU32(&layerInfo, uint32(extra.Len()))
		layerInfo.Write(extra.Bytes())
	}

	for _, sp := range specs {
		for _, val := range []uint8{sp.a, sp.r, sp.g, sp.b} {
			writeU16(&layerInfo, 0)
			layerInfo.Write([]byte{val, val, val, val})
		}
	}

	var layerSection bytes.Buffer
	writeU32(&layerSection, uint32(layerInfo.Len()))
	layerSection.Write(layerInfo.Bytes())

	writeU32(&buf, uint32(layerSection.Len()))
	buf.Write(layerSection.Bytes())

	writeU16(&buf, 0)
	buf.Write([]byte{128, 128, 128, 128})
	buf.Write([]byte{0, 0, 0, 0})
	buf.Write([]byte{128, 128, 128, 128})
	buf.Write([]byte{255, 255, 255, 255})

	return buf.Bytes()
}

func TestDecodePSDDocumentAndCompositeToggle(t *testing.T) {
	doc, err := DecodePSDDocument(buildTestTwoLayerPSD())
	if err != nil {
		t.Fatalf("DecodePSDDocument failed: %v", err)
	}
	if len(doc.Layers) != 2 {
		t.Fatalf("expected 2 layers, got %d", len(doc.Layers))
	}
	if doc.Layers[0].Name != "Background" || doc.Layers[1].Name != "Overlay" {
		t.Fatalf("unexpected layer names: %q, %q", doc.Layers[0].Name, doc.Layers[1].Name)
	}
	if !doc.HasPixelLayers() {
		t.Fatal("expected HasPixelLayers() to be true")
	}

	both := doc.CompositeLayers(nil)
	if both == nil {
		t.Fatal("expected non-nil composite image")
	}
	r0, _, b0, a0 := both.RGBAAt(0, 0).R, both.RGBAAt(0, 0).G, both.RGBAAt(0, 0).B, both.RGBAAt(0, 0).A
	if a0 != 255 || r0 < 100 || b0 < 100 {
		t.Fatalf("expected blended red+blue pixel, got rgba=(%d,%d,%d)", r0, b0, a0)
	}

	hide := false
	onlyBg := doc.CompositeLayers([]PSDLayerOverride{{Index: 1, Visible: &hide}})
	c := onlyBg.RGBAAt(0, 0)
	if c.R != 255 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("expected pure red when hiding top layer, got %+v", c)
	}
}
