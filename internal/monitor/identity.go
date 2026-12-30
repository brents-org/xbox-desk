package monitor

import "strings"

const (
	displaySegment = "DISPLAY"
	monitorSegment = "MONITOR"
	pathHash       = '#'
	pathBackslash  = '\\'
)

func ModelID(devicePath string) string {
	segments := strings.FieldsFunc(devicePath, func(r rune) bool { return r == pathHash || r == pathBackslash })
	for i := 0; i < len(segments)-1; i++ {
		if strings.EqualFold(segments[i], displaySegment) || strings.EqualFold(segments[i], monitorSegment) {
			return segments[i+1]
		}
	}
	return ""
}

func Matches(devicePath, modelID string) bool {
	id := ModelID(devicePath)
	return id != "" && strings.EqualFold(id, modelID)
}
