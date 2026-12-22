package main

// What the app keeps, whole, to compare before and after: every row of the database, every file of the volume.

import (
	"database/sql"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// rows is every row of every table of the database at path, each as text, sorted.
func rows(t *testing.T, path string) map[string][]string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list := func(query string) []string {
		rs, err := db.QueryContext(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Close()
		cols, _ := rs.Columns()
		var out []string
		for rs.Next() {
			row, to, text := make([]any, len(cols)), make([]any, len(cols)), make([]string, len(cols))
			for i := range row {
				to[i] = &row[i]
			}
			if err := rs.Scan(to...); err != nil {
				t.Fatal(err)
			}
			for i, c := range cols {
				text[i] = fmt.Sprintf("%s=%v", c, row[i])
			}
			out = append(out, strings.Join(text, " "))
		}
		if err := rs.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := map[string][]string{}
	for _, r := range list("SELECT name FROM sqlite_schema WHERE type = 'table'") {
		name := strings.TrimPrefix(r, "name=")
		all[name] = list(`SELECT * FROM "` + name + `"`)
		slices.Sort(all[name])
	}
	return all
}

// differ are the tables whose rows aren't the same in a and b.
func differ(a, b map[string][]string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(a)) {
		if !slices.Equal(a[name], b[name]) {
			out = append(out, name)
		}
	}
	return out
}

// edited is rs with each match of the pattern replaced, sorted.
func edited(rs []string, pattern, by string) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = regexp.MustCompile(pattern).ReplaceAllString(r, by)
	}
	slices.Sort(out)
	return out
}

// volume is every file under the data directory but the database's, with its bytes.
func volume(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), "kipitshare.db") {
			return err
		}
		b, err := os.ReadFile(p)
		all[strings.TrimPrefix(p, dir)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}
