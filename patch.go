package deeplink

// LinkPatch is a partial update for [Service.Update]: a nil field is left
// alone, a pointer to the zero value clears it.
type LinkPatch struct {
	URL         *string        `json:"url,omitempty"`
	Title       *string        `json:"title,omitempty"`
	Description *string        `json:"description,omitempty"`
	ImageURL    *string        `json:"image_url,omitempty"`
	ImageWidth  *int           `json:"image_width,omitempty"`
	ImageHeight *int           `json:"image_height,omitempty"`
	ImageAlt    *string        `json:"image_alt,omitempty"`
	OGType      *string        `json:"og_type,omitempty"`
	Locale      *string        `json:"locale,omitempty"`
	Tags        *[]string      `json:"tags,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// applyTo copies the set fields onto dst.
func (p *LinkPatch) applyTo(dst *Link) {
	if p.URL != nil {
		dst.URL = *p.URL
	}
	if p.Title != nil {
		dst.Title = *p.Title
	}
	if p.Description != nil {
		dst.Description = *p.Description
	}
	if p.ImageURL != nil {
		dst.ImageURL = *p.ImageURL
	}
	if p.ImageWidth != nil {
		dst.ImageWidth = *p.ImageWidth
	}
	if p.ImageHeight != nil {
		dst.ImageHeight = *p.ImageHeight
	}
	if p.ImageAlt != nil {
		dst.ImageAlt = *p.ImageAlt
	}
	if p.OGType != nil {
		dst.OGType = *p.OGType
	}
	if p.Locale != nil {
		dst.Locale = *p.Locale
	}
	if p.Tags != nil {
		dst.Tags = *p.Tags
	}
	if p.Metadata != nil {
		dst.Metadata = p.Metadata
	}
}

// reprocess reports whether the patch changes what processors read.
func (p *LinkPatch) reprocess() bool {
	return p.URL != nil || p.Metadata != nil
}
