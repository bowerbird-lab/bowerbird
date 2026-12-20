package applogic

import (
	"fmt"
	"slices"
	"strings"
)

const (
	FilterType        = "type"
	FilterColor       = "color"
	FilterFolder      = "folder"
	FilterOrientation = "orientation"
	FilterSize        = "size"
	FilterURL         = "url"
	FilterNotes       = "notes"
	FilterRating      = "rating"

	FilterFolderUncategorized = "none"
)

var AllFilterCriteria = []string{
	FilterType,
	FilterColor,
	FilterFolder,
	FilterOrientation,
	FilterSize,
	FilterURL,
	FilterNotes,
	FilterRating,
}

var DefaultPinnedFilterCriteria = []string{
	FilterType,
	FilterColor,
	FilterFolder,
	FilterOrientation,
}

var PresetFilterColors = []string{
	"#EF4444", "#F97316", "#EAB308", "#22C55E",
	"#14B8A6", "#3B82F6", "#6366F1", "#A855F7",
	"#EC4899", "#78350F", "#171717", "#737373",
	"#F5F5F5",
}

type Filters struct {
	Types        []string
	Colors       []string
	Folders      []string
	Ratings      []int
	Orientations []string
	Sizes        []string
	Has          []string
	No           []string
	Unrated      bool
}

func IsFilterCriterion(id string) bool {
	return slices.Contains(AllFilterCriteria, id)
}

func CloneFilters(f Filters) Filters {
	return Filters{
		Types:        slices.Clone(f.Types),
		Colors:       slices.Clone(f.Colors),
		Folders:      slices.Clone(f.Folders),
		Ratings:      slices.Clone(f.Ratings),
		Orientations: slices.Clone(f.Orientations),
		Sizes:        slices.Clone(f.Sizes),
		Has:          slices.Clone(f.Has),
		No:           slices.Clone(f.No),
		Unrated:      f.Unrated,
	}
}

func FiltersEqual(a, b Filters) bool {
	return a.Unrated == b.Unrated &&
		slices.Equal(a.Types, b.Types) &&
		slices.Equal(a.Colors, b.Colors) &&
		slices.Equal(a.Folders, b.Folders) &&
		slices.Equal(a.Ratings, b.Ratings) &&
		slices.Equal(a.Orientations, b.Orientations) &&
		slices.Equal(a.Sizes, b.Sizes) &&
		slices.Equal(a.Has, b.Has) &&
		slices.Equal(a.No, b.No)
}

func FilterCriterionActive(f Filters, id string) bool {
	switch id {
	case FilterType:
		return len(f.Types) > 0
	case FilterColor:
		return len(f.Colors) > 0
	case FilterFolder:
		return len(f.Folders) > 0
	case FilterOrientation:
		return len(f.Orientations) > 0
	case FilterSize:
		return len(f.Sizes) > 0
	case FilterURL:
		return slices.Contains(f.Has, "url") || slices.Contains(f.No, "url")
	case FilterNotes:
		return slices.Contains(f.Has, "note") || slices.Contains(f.No, "note")
	case FilterRating:
		return len(f.Ratings) > 0 || f.Unrated
	default:
		return false
	}
}

func HasActiveFilters(f Filters) bool {
	for _, id := range AllFilterCriteria {
		if FilterCriterionActive(f, id) {
			return true
		}
	}
	return false
}

func VisibleFilterCriteria(pinned []string, f Filters) []string {
	pinSet := make(map[string]bool, len(pinned))
	for _, id := range pinned {
		if IsFilterCriterion(id) {
			pinSet[id] = true
		}
	}
	out := make([]string, 0, len(AllFilterCriteria))
	for _, id := range AllFilterCriteria {
		if pinSet[id] || FilterCriterionActive(f, id) {
			out = append(out, id)
		}
	}
	return out
}

func TogglePinnedFilter(pinned []string, id string) []string {
	if !IsFilterCriterion(id) {
		return pinned
	}
	set := make(map[string]bool, len(pinned)+1)
	for _, cur := range pinned {
		if IsFilterCriterion(cur) {
			set[cur] = true
		}
	}
	if set[id] {
		delete(set, id)
	} else {
		set[id] = true
	}
	out := make([]string, 0, len(set))
	for _, cur := range AllFilterCriteria {
		if set[cur] {
			out = append(out, cur)
		}
	}
	return out
}

func (f *Filters) SetSingleValue(field, value string) {
	var dst *[]string
	switch field {
	case FilterType:
		dst = &f.Types
	case FilterColor:
		dst = &f.Colors
	case FilterFolder:
		dst = &f.Folders
	case FilterOrientation:
		dst = &f.Orientations
	case FilterSize:
		dst = &f.Sizes
	default:
		return
	}
	if value == "" {
		*dst = nil
	} else {
		*dst = []string{value}
	}
}

func (f *Filters) SetPresence(field, mode string) {
	f.Has = slices.DeleteFunc(slices.Clone(f.Has), func(s string) bool { return s == field })
	f.No = slices.DeleteFunc(slices.Clone(f.No), func(s string) bool { return s == field })
	switch mode {
	case "has":
		f.Has = append(f.Has, field)
	case "empty":
		f.No = append(f.No, field)
	}
}

func (f *Filters) SetRating(stars int, unrated bool) {
	f.Unrated = unrated
	if stars > 0 {
		f.Ratings = []int{stars}
	} else {
		f.Ratings = nil
	}
}

func BuildQueryString(nav, rawQuery string, f Filters) string {
	var parts []string
	if s := strings.TrimSpace(rawQuery); s != "" {
		parts = append(parts, s)
	}
	switch {
	case nav == "untagged":
		parts = append(parts, "is:untagged")
	case nav == "uncategorized":
		parts = append(parts, "is:uncategorized")
	case strings.HasPrefix(nav, "tag:"):
		if tag := strings.TrimPrefix(nav, "tag:"); tag != "" {
			parts = append(parts, quoteFilterValue("tag", tag))
		}
	}
	for _, t := range f.Types {
		parts = append(parts, "type:"+t)
	}
	for _, c := range f.Colors {
		parts = append(parts, "color:"+c)
	}
	for _, folder := range f.Folders {
		parts = append(parts, "folder:"+folder)
	}
	for _, r := range f.Ratings {
		parts = append(parts, fmt.Sprintf("rating:%d", r))
	}
	for _, o := range f.Orientations {
		parts = append(parts, "orientation:"+o)
	}
	for _, s := range f.Sizes {
		parts = append(parts, "size:"+s)
	}
	for _, h := range f.Has {
		parts = append(parts, "has:"+h)
	}
	for _, n := range f.No {
		parts = append(parts, "no:"+n)
	}
	return strings.Join(parts, " ")
}

func quoteFilterValue(key, val string) string {
	if strings.ContainsAny(val, " \t\"") {
		escaped := strings.ReplaceAll(val, `"`, `\"`)
		return fmt.Sprintf(`%s:"%s"`, key, escaped)
	}
	return key + ":" + val
}
