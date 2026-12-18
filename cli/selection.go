package main

import (
	"regexp"
	"strings"
)

var (
	pageCount = regexp.MustCompile(`(?i)(^|\s)[x×]\s*\d+\b`)
	pageIcon  = regexp.MustCompile(`(?i)\b(?:crop|aspect_ratio)_[\w-]+`)
	pageRatio = regexp.MustCompile(`(?i)\b(?:(?:crop|aspect_ratio)_)?([1-9]\d?)\s*[_:：/]\s*([1-9]\d?)\b`)
)

// Remove display metadata even if the icon has no known numeric ratio.
// Match the remaining label exactly: a new model must not silently become
// Nano Banana just because its name starts with the same words.
func modelLabel(settings string) string {
	label := strings.TrimPrefix(strings.TrimSpace(settings), "🍌")
	label = pageCount.ReplaceAllString(label, " ")
	label = pageRatio.ReplaceAllString(label, " ")
	return strings.Join(strings.Fields(pageIcon.ReplaceAllString(label, " ")), " ")
}

func aspectFromSettings(settings string) string {
	if m := pageRatio.FindStringSubmatch(settings); m != nil {
		return m[1] + ":" + m[2]
	}
	switch strings.ToLower(pageIcon.FindString(settings)) {
	case "crop_square":
		return "1:1"
	case "crop_portrait":
		return "3:4"
	case "crop_landscape":
		return "4:3"
	}
	return ""
}

// The extension reports separate fields. Older status replies only contain
// the original settings text, which is also the pre-submit snapshot.
func pageSelection(page params) (*imageModel, string) {
	settings, _ := page["settings"].(string)
	label, ok := page["modelName"].(string)
	if !ok {
		label = modelLabel(settings)
	}
	aspect, ok := page["aspectRatio"].(string)
	if !ok {
		aspect = aspectFromSettings(settings)
	} else if !ratioPattern.MatchString(aspect) {
		aspect = ""
	}
	for i := range imageModels {
		if strings.EqualFold(label, imageModels[i].Label) {
			return &imageModels[i], aspect
		}
	}
	return nil, aspect
}

func describeSelection(out, page params) {
	model, aspect := pageSelection(page)
	out["modelId"], out["modelName"], out["aspectRatio"] = nil, nil, nil
	if model != nil {
		out["modelId"], out["modelName"] = model.Name, model.Label
	}
	if aspect != "" {
		out["aspectRatio"] = aspect
	}
}
