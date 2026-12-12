package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// AvatarSpec configures a round avatar for a person or account.
type AvatarSpec struct {
	TestID string
	Name   string
	Image  nsgocore.ImageSource
	Status nsui.AvatarStatus
	Size   nsgocore.Points
	Label  string
	Style  nsgocore.Style

	// UIStyle selects the unified ringed avatar or the platform-native one.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Avatar renders an avatar with the app's UIStyle.
func Avatar(cx *nsgocore.Scope, spec AvatarSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nsui.Avatar{
			TestID: spec.TestID,
			Name:   spec.Name,
			Image:  spec.Image,
			Status: spec.Status,
			Size:   spec.Size,
			Label:  spec.Label,
			Style:  spec.Style,
		}
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledAvatar(cx, spec)
	})
}

func styledAvatar(cx *nsgocore.Scope, spec AvatarSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	size := spec.Size
	if size <= 0 {
		size = AdaptivePoints(cx, 32, 36)
	}
	st := nsgocore.Style{
		BorderWidth: 2,
		BorderColor: colors.Surface(),
		Shadows:     []nsgocore.BoxShadow{nsui.Shadow(0, 1, 2, 0, nsui.Alpha(colors.Text(), 0.12))},
	}.Merge(spec.Style)
	return nsui.Avatar{
		TestID: spec.TestID,
		Name:   spec.Name,
		Image:  spec.Image,
		Status: spec.Status,
		Size:   size,
		Label:  spec.Label,
		Style:  st,
	}
}

// AvatarGroupSpec configures an overlapping row of avatars.
type AvatarGroupSpec struct {
	TestID    string
	Members   []nsui.AvatarGroupMember
	Max       int
	Size      nsgocore.Points
	Label     string
	MoreLabel func(n int) string
	Style     nsgocore.Style

	UIStyle func() UIStyle
}

// AvatarGroup renders a group of avatars with the app's UIStyle.
func AvatarGroup(cx *nsgocore.Scope, spec AvatarGroupSpec) nsgocore.Node {
	st := spec.Style
	if !IsNativeUIStyle(spec.UIStyle) {
		st = st.Merge(nsgocore.Style{BorderWidth: 2, BorderColor: nsui.ColorsOf(cx).Surface()})
	}
	return nsui.AvatarGroup{
		TestID:    spec.TestID,
		Members:   spec.Members,
		Max:       spec.Max,
		Size:      spec.Size,
		Label:     spec.Label,
		MoreLabel: spec.MoreLabel,
		Style:     st,
	}
}
