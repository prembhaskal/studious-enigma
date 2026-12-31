package store

import (
	"encoding/json"
	"fmt"
)

// Scene is a parsed .excalidraw document.
type Scene map[string]any

// ValidateScene parses and minimally validates a scene. It fails if data isn't one.
func ValidateScene(data []byte) (Scene, error) {
	var s Scene
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, ErrNotAScene
	}
	if t, _ := s["type"].(string); t != "excalidraw" {
		return nil, ErrNotAScene
	}
	if _, ok := s["elements"].([]any); !ok {
		return nil, ErrNotAScene
	}
	return s, nil
}

// LossProblems lists ways in which replacing old with new would lose data the
// user probably didn't mean to lose.
func LossProblems(old, new Scene) []string {
	var problems []string

	oldCount := len(liveElements(old))
	newElements := liveElements(new)
	if len(newElements) == 0 && oldCount > 0 {
		problems = append(problems,
			fmt.Sprintf("The diagram would be emptied (the file on disk has %d elements).", oldCount))
	}

	// An image element whose bytes exist on disk but are missing from the new payload
	// would render as a broken image forever after this save.
	oldFiles, _ := old["files"].(map[string]any)
	newFiles, _ := new["files"].(map[string]any)
	lost := 0
	for _, el := range newElements {
		if t, _ := el["type"].(string); t != "image" {
			continue
		}
		id, ok := el["fileId"].(string)
		if !ok {
			continue
		}
		if !hasData(newFiles[id]) && hasData(oldFiles[id]) {
			lost++
		}
	}
	if lost > 0 {
		problems = append(problems, fmt.Sprintf("%d embedded image(s) would lose their image data.", lost))
	}
	return problems
}

func liveElements(s Scene) []map[string]any {
	var out []map[string]any
	els, _ := s["elements"].([]any)
	for _, e := range els {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if deleted, _ := m["isDeleted"].(bool); deleted {
			continue
		}
		out = append(out, m)
	}
	return out
}

func hasData(file any) bool {
	f, ok := file.(map[string]any)
	if !ok {
		return false
	}
	url, _ := f["dataURL"].(string)
	return url != ""
}
