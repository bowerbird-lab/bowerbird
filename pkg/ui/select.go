package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// SelectSpec configures a typed dropdown select control.
type SelectSpec[T comparable] struct {
	TestID            string
	Label             string
	Placeholder       string
	Value             func() T
	Options           []nsui.Option[T]
	OnChange          func(T)
	Searchable        bool
	SearchPlaceholder string
	Empty             string
	Width             nsgocore.Points
	Style             nsgocore.Style
}

// Select builds an nsui.Select with mobile touch-target sizing on Android/iOS.
func Select[T comparable](spec SelectSpec[T]) nsui.Select[T] {
	st := spec.Style
	if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
	}
	if IsMobile() {
		var zeroLen nsgocore.Length
		if st.MinHeight == zeroLen && st.Height == zeroLen {
			st.MinHeight = nsgocore.Pt(MobileSelectMinHeight)
		}
		if st.FontSize <= 0 {
			st.FontSize = 14
		}
	}
	return nsui.Select[T]{
		TestID:            spec.TestID,
		Label:             spec.Label,
		Placeholder:       spec.Placeholder,
		Value:             spec.Value,
		Options:           spec.Options,
		OnChange:          spec.OnChange,
		Searchable:        spec.Searchable,
		SearchPlaceholder: spec.SearchPlaceholder,
		Empty:             spec.Empty,
		Style:             st,
	}
}

// FilterSelect renders a compact pill-height dropdown used across the filter bar,
// expanding to a touch-friendly height on mobile.
func FilterSelect(spec SelectSpec[string]) nsui.Select[string] {
	width := nsgocore.Points(132)
	height := nsgocore.Points(28)
	fontSize := nsgocore.Points(12)
	if IsMobile() {
		width = 140
		height = 36
		fontSize = 13
	}
	pill := nsgocore.Style{
		Width:    nsgocore.Pt(width),
		Height:   nsgocore.Pt(height),
		FontSize: fontSize,
	}
	if spec.Width > 0 {
		pill.Width = nsgocore.Pt(spec.Width)
		spec.Width = 0
	}
	spec.Style = pill.Merge(spec.Style)
	return Select(spec)
}
