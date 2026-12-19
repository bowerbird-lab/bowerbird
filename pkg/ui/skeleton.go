package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

type SkeletonSpec struct {
	TestID string
	Label  string
	Lines  int
	Avatar bool
	Style  nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func Skeleton(cx *nsgocore.Scope, spec SkeletonSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nsui.Skeleton{TestID: spec.TestID, Label: spec.Label, Lines: spec.Lines, Avatar: spec.Avatar, Style: spec.Style}
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return nsui.Skeleton{
			TestID: spec.TestID, Label: spec.Label, Lines: spec.Lines, Avatar: spec.Avatar,
			Style: spec.Style.Merge(nsgocore.Style{CornerRadius: 6}),
		}
	})
}

type SkeletonBlockSpec struct {
	Width  nsgocore.Length
	Height nsgocore.Length
	Round  bool
	Index  int
	Style  nsgocore.Style

	UIStyle func() UIStyle
}

func SkeletonBlock(cx *nsgocore.Scope, spec SkeletonBlockSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nsui.SkeletonBlock{Width: spec.Width, Height: spec.Height, Round: spec.Round, Index: spec.Index, Style: spec.Style}
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return nsui.SkeletonBlock{
			Width: spec.Width, Height: spec.Height, Round: spec.Round, Index: spec.Index,
			Style: spec.Style.Merge(nsgocore.Style{CornerRadius: 6}),
		}
	})
}

type SkeletonContentSpec struct {
	TestID      string
	Loading     func() bool
	Placeholder SkeletonSpec
	Children    []nsgocore.Node
	Style       nsgocore.Style

	UIStyle func() UIStyle
}

func SkeletonContent(cx *nsgocore.Scope, spec SkeletonContentSpec) nsgocore.Node {
	placeholder := SkeletonSpec{
		TestID:  spec.Placeholder.TestID,
		Label:   spec.Placeholder.Label,
		Lines:   spec.Placeholder.Lines,
		Avatar:  spec.Placeholder.Avatar,
		Style:   spec.Placeholder.Style,
		UIStyle: spec.UIStyle,
	}
	if !IsNativeUIStyle(spec.UIStyle) {
		placeholder.Style = placeholder.Style.Merge(nsgocore.Style{CornerRadius: 6})
	}
	return nsui.SkeletonContent{
		TestID:  spec.TestID,
		Loading: spec.Loading,
		Placeholder: nsui.Skeleton{
			TestID: placeholder.TestID,
			Label:  placeholder.Label,
			Lines:  placeholder.Lines,
			Avatar: placeholder.Avatar,
			Style:  placeholder.Style,
		},
		Children: spec.Children,
		Style:    spec.Style,
	}
}
