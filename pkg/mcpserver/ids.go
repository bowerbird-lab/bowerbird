package mcpserver

import (
	"fmt"
	"strings"
)

const QualifiedIDSeparator = ":"

func FormatQualifiedID(libraryID, itemID string) string {
	lib := strings.TrimSpace(libraryID)
	id := strings.TrimSpace(itemID)
	if id == "" {
		return ""
	}
	if lib == "" {
		return id
	}
	return lib + QualifiedIDSeparator + id
}

func ParseItemRef(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	lib, id, ok := strings.Cut(trimmed, QualifiedIDSeparator)
	if !ok {
		return "", trimmed
	}
	lib = strings.TrimSpace(lib)
	id = strings.TrimSpace(id)
	if lib == "" || id == "" || strings.ContainsAny(lib, "/\\") || strings.ContainsAny(id, ":/\\") {
		return "", trimmed
	}
	if len(lib) == 1 && ((lib[0] >= 'a' && lib[0] <= 'z') || (lib[0] >= 'A' && lib[0] <= 'Z')) {
		return "", trimmed
	}
	return lib, id
}

func ResolveItemRef(explicitLibrary, raw string) (string, string, error) {
	expLib := strings.TrimSpace(explicitLibrary)
	refLib, itemID := ParseItemRef(raw)
	if itemID == "" {
		return expLib, "", nil
	}
	if refLib == "" {
		return expLib, itemID, nil
	}
	if expLib == "" {
		return refLib, itemID, nil
	}
	if expLib == refLib {
		return expLib, itemID, nil
	}
	return "", "", fmt.Errorf("%w: %s vs %s", ErrLibraryMismatch, refLib, expLib)
}
