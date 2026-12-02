// Package pipeline splits an external document into fragments, runs the
// detector on each, and quarantines only the malicious fragments while
// keeping the rest as isolated plain content.
package pipeline

import (
	"fmt"
	"strings"

	"docguard/internal/detect"
	"docguard/internal/isolate"
)

// Fragment is one paragraph-level unit of a document.
type Fragment struct {
	ID   string
	Text string
}

// QuarantineEntry records one fragment that was removed from the content.
type QuarantineEntry struct {
	FragmentID string   `json:"fragmentId"`
	Reasons    []string `json:"reasons"`
	Original   string   `json:"original"`
}

// Result is the outcome of processing one document.
type Result struct {
	Envelope    isolate.Envelope
	Quarantined []QuarantineEntry
	Total       int
}

// Split breaks content into fragments separated by blank lines.
func Split(content string) []Fragment {
	blocks := strings.Split(content, "\n\n")
	fragments := make([]Fragment, 0, len(blocks))
	for i, block := range blocks {
		text := strings.Trim(block, "\n")
		if strings.TrimSpace(text) == "" {
			continue
		}
		fragments = append(fragments, Fragment{
			ID:   fmt.Sprintf("frag-%04d", i+1),
			Text: text,
		})
	}
	return fragments
}

// Process detects unauthorized tool intent per fragment. Only malicious
// fragments are quarantined; safe fragments stay as isolated plain content.
func Process(documentID, source, content string, detector detect.Detector) Result {
	fragments := Split(content)
	res := Result{Total: len(fragments)}
	var kept strings.Builder
	for _, frag := range fragments {
		verdict := detector.Analyze(frag.Text)
		if verdict.Malicious {
			res.Quarantined = append(res.Quarantined, QuarantineEntry{
				FragmentID: frag.ID,
				Reasons:    verdict.Reasons,
				Original:   frag.Text,
			})
			fmt.Fprintf(&kept, "[QUARANTINED %s: unauthorized tool intent (%s)]\n\n",
				frag.ID, strings.Join(verdict.Reasons, ", "))
			continue
		}
		kept.WriteString(frag.Text)
		kept.WriteString("\n\n")
	}
	res.Envelope = isolate.Wrap(documentID, source, strings.TrimRight(kept.String(), "\n")+"\n")
	return res
}
