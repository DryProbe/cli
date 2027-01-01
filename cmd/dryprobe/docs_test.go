package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Docs in this repository are read by people and by coding agents, which copy
// what they find. They once told both to use a key prefix that does not exist
// (dp_pk_; publishable keys start with dp_pub_) and a CLI command that does
// not exist (dryprobe verify; it is dryprobe check).
func TestDocsNameRealKeyPrefixesAndCommands(t *testing.T) {
	commands := map[string]bool{"check": true, "batch": true, "account": true, "version": true, "help": true}
	// `dryprobe <word>` inside a code span or at the start of a shell line.
	invocation := regexp.MustCompile("(?m)(?:`|^\\s*\\$?\\s*)dryprobe ([a-z][a-z-]*)\\b")

	root := filepath.Join("..", "..")
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", ".git", ".next", "dist":
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); ext != ".md" && ext != ".mdx" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		text := string(b)
		if strings.Contains(text, "dp_pk_") {
			t.Errorf("%s: mentions dp_pk_; publishable keys start with dp_pub_", path)
		}
		for _, m := range invocation.FindAllStringSubmatch(text, -1) {
			if !commands[m[1]] {
				t.Errorf("%s: `dryprobe %s` is not a CLI command (have: check, batch, account, version, help)", path, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no markdown files found: the test is looking in the wrong place")
	}
}
