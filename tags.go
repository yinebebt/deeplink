package deeplink

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// Tag limits enforced by [NormalizeTags].
const (
	MaxTags   = 20
	MaxTagLen = 32
)

// NormalizeTags trims, lowercases, strips a leading "#", joins inner
// whitespace with "-", dedupes and sorts. It returns nil when none remain,
// and a 400 [Error] past [MaxTags] tags or [MaxTagLen] runes.
func NormalizeTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.ToLower(strings.Join(strings.Fields(strings.TrimPrefix(strings.TrimSpace(raw), "#")), "-"))
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > MaxTagLen {
			return nil, NewError(fmt.Errorf("tag %q too long", tag), http.StatusBadRequest,
				fmt.Sprintf("tags must be at most %d characters", MaxTagLen))
		}
		out = append(out, tag)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) > MaxTags {
		return nil, NewError(fmt.Errorf("%d tags", len(out)), http.StatusBadRequest,
			fmt.Sprintf("at most %d tags per link", MaxTags))
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}
