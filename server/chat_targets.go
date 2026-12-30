package server

import "strings"

// extractChatTargets returns every target the operator named in a chat
// message. Full URLs are used as the target text; if none are found, the
// single best target of the message is used. Duplicates by host are removed.
func extractChatTargets(msg string) []chatTarget {
	var out []chatTarget
	seen := map[string]bool{}
	add := func(kind, value, targetURL string) {
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		out = append(out, chatTarget{kind: kind, value: value, targetURL: targetURL})
	}
	for _, r := range reURL.FindAllStringIndex(msg, -1) {
		sub := strings.TrimSpace(msg[r[0]:r[1]])
		if sub == "" {
			continue
		}
		kind, value, targetURL, ok := parseInitialGoalTarget(sub, nil, false)
		if ok {
			add(kind, value, targetURL)
		}
	}
	if len(out) == 0 {
		if kind, value, targetURL, ok := parseInitialGoalTarget(msg, nil, false); ok {
			add(kind, value, targetURL)
		}
	}
	return out
}
