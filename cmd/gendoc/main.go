// Copyright © 2025 The Homeport Team
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/homeport/dyff/internal/cmd"
	"github.com/spf13/cobra/doc"
)

const targetDir = ".docs/commands"

func main() {
	if err := mainE(); err != nil {
		log.Fatal(err)
	}
}

func mainE() error {
	rcmd := cmd.NewRootCmd()
	rcmd.Use = "dyff"
	rcmd.Short = "dyff"
	rcmd.DisableAutoGenTag = true

	if err := os.RemoveAll(targetDir); err != nil {
		return err
	}

	if err := os.MkdirAll(targetDir, os.FileMode(0755)); err != nil {
		return err
	}

	if err := doc.GenMarkdownTree(rcmd, targetDir); err != nil {
		return err
	}

	return normalizeGeneratedFlagUsages(targetDir)
}

func normalizeGeneratedFlagUsages(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		normalized := normalizeMarkdownFlagUsages(string(content))
		if err := os.WriteFile(path, []byte(normalized), 0644); err != nil {
			return err
		}
	}

	return nil
}

func normalizeMarkdownFlagUsages(markdown string) string {
	const optionalBooleanValue = "[=true|false]"
	lines := strings.Split(markdown, "\n")
	for start := 0; start < len(lines); start++ {
		if lines[start] != "```" {
			continue
		}

		end := start + 1
		for end < len(lines) && lines[end] != "```" {
			end++
		}
		if end == len(lines) {
			break
		}

		usageColumn := -1
		for _, line := range lines[start+1 : end] {
			if marker := strings.Index(line, optionalBooleanValue); marker >= 0 {
				usageColumn = marker + len(optionalBooleanValue)
				for usageColumn < len(line) && line[usageColumn] == ' ' {
					usageColumn++
				}
				break
			}
		}

		if usageColumn >= 0 {
			fields := make([]string, end-start-1)
			maxFieldWidth := 0
			for i, line := range lines[start+1 : end] {
				if !isMarkdownFlagUsage(line) || usageColumn > len(line) {
					continue
				}
				field := strings.TrimRight(line[:usageColumn], " ")
				field = strings.ReplaceAll(field, optionalBooleanValue, "")
				fields[i] = field
				if len(field) > maxFieldWidth {
					maxFieldWidth = len(field)
				}
			}

			newUsageColumn := maxFieldWidth + 3
			for i := start + 1; i < end; i++ {
				field := fields[i-start-1]
				if field == "" {
					continue
				}
				description := ""
				if usageColumn <= len(lines[i]) {
					description = lines[i][usageColumn:]
				}
				lines[i] = field + strings.Repeat(" ", newUsageColumn-len(field)) + description
			}
		}

		start = end
	}

	return strings.Join(lines, "\n")
}

func isMarkdownFlagUsage(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	return strings.HasPrefix(trimmed, "--") || (strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, ", --"))
}
