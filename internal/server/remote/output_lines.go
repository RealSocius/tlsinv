package remote

import "strings"

// OutputLines splits a command's stdout into lines, without the trailing
// newline.
func OutputLines(stdout string) []string {
	return strings.Split(strings.TrimSpace(stdout), "\n")
}

// LastLine is the last line of text, such as the summary of a transcript.
func LastLine(text string) string {
	lines := OutputLines(text)
	return lines[len(lines)-1]
}
