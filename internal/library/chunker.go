package library

import (
	"strings"
	"unicode/utf8"
)

// ChunkText splits text into overlapping passages by rune count.
func ChunkText(text string, size, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if size <= 0 {
		size = 700
	}
	if overlap < 0 || overlap >= size {
		overlap = size / 10
	}
	runes := []rune(text)
	if len(runes) <= size {
		return []string{string(runes)}
	}
	var out []string
	for start := 0; start < len(runes); {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		out = append(out, strings.TrimSpace(string(runes[start:end])))
		if end == len(runes) {
			break
		}
		start = end - overlap
	}
	return out
}

func approxTokens(s string) int {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}
