// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package brauctrl

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var (
	jsTextRe  = regexp.MustCompile("(?:^|[^\\w.$])(?:t|N_)\\(\\s*('(?:[^'\\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\\n]|\\\\.)*\"|`[^`$\\\\]*`)")
	htmlI18n  = regexp.MustCompile(`data-i18n(?:-[a-z-]+)?="([^"]+)"`)
	placeHold = regexp.MustCompile(`\{(\w+)\}`)
	// the messages of the Go sources: i18n.T/M/N and the findings of a conversion
	goTextRe = regexp.MustCompile("(?:i18n\\.[TMN]|\\.warn|\\.fail)\\(\\s*(\"(?:[^\"\\\\\\n]|\\\\.)*\"|`[^`]*`)")
)

func jsUnquote(lit string) string {
	body := lit[1 : len(lit)-1]
	if lit[0] == '\'' {
		body = strings.ReplaceAll(strings.ReplaceAll(body, `\'`, "\x00"), `"`, `\"`)
		body = strings.ReplaceAll(body, "\x00", "'")
		lit = `"` + body + `"`
	}
	if lit[0] == '`' {
		return body
	}
	s, err := strconv.Unquote(lit)
	if err != nil {
		return body
	}
	return s
}

// usedTexts lists every text of the program: the messages in the Go sources, the texts passed to t()/N_() in the
// scripts and the data-i18n attributes of index.html.
func usedTexts(t *testing.T) map[string]string {
	t.Helper()
	found := map[string]string{}
	add := func(text, where string) {
		// a text that is only a placeholder needs no translation
		if found[text] == "" && placeHold.ReplaceAllString(text, "") != "" {
			found[text] = where
		}
	}
	names, err := fs.Glob(Web, "*.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(names, "index.html") {
		b, err := fs.ReadFile(Web, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range jsTextRe.FindAllStringSubmatch(string(b), -1) {
			add(jsUnquote(m[1]), name)
		}
		for _, m := range htmlI18n.FindAllStringSubmatch(string(b), -1) {
			add(m[1], name)
		}
	}
	err = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range goTextRe.FindAllStringSubmatch(line, -1) {
				text, err := strconv.Unquote(m[1])
				if err != nil {
					t.Errorf("%s: %v", path, err)
				}
				add(text, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func placeholders(s string) string {
	var out []string
	for _, m := range placeHold.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// Every file in web/locales has a translation for every text of the program and nothing else.
func TestEveryLanguageIsComplete(t *testing.T) {
	used := usedTexts(t)
	if len(used) < 200 {
		t.Fatalf("found only %d texts – is the search path right?", len(used))
	}
	files, err := fs.Glob(Web, "locales/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no language files: %v", err)
	}
	for _, f := range files {
		t.Run(f, func(t *testing.T) {
			b, err := fs.ReadFile(Web, f)
			if err != nil {
				t.Fatal(err)
			}
			dict := map[string]string{}
			if err := json.Unmarshal(b, &dict); err != nil {
				t.Fatal(err)
			}
			var missing, stale []string
			for text, file := range used {
				if _, ok := dict[text]; !ok {
					missing = append(missing, file+": "+text)
				}
			}
			for k, v := range dict {
				if _, ok := used[k]; !ok {
					stale = append(stale, k)
				}
				if placeholders(v) != placeholders(k) {
					t.Errorf("placeholders differ: %s", k)
				}
				if strings.TrimSpace(v) == "" {
					t.Errorf("empty translation: %s", k)
				}
			}
			sort.Strings(missing)
			sort.Strings(stale)
			if len(missing) > 0 {
				t.Errorf("missing in %s:\n%s", f, strings.Join(missing, "\n"))
			}
			if len(stale) > 0 {
				t.Errorf("unused entries in %s:\n%s", f, strings.Join(stale, "\n"))
			}
		})
	}
}

// The program is passed on alone, so it carries the licenses of what it contains.
func TestLicensesAreEmbedded(t *testing.T) {
	var all string
	for _, l := range Licenses() {
		all += l.Text + "\n"
	}
	for _, name := range []string{"LICENSE", "third_party/go/LICENSE", "LICENSES/Apache-2.0.txt"} {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(all, strings.TrimSpace(string(text))) {
			t.Errorf("the licenses lack %s", name)
		}
	}
}
