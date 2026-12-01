package service_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wakewon/bob-plugin-mdict/internal/config"
	"github.com/wakewon/bob-plugin-mdict/internal/service"
	"github.com/wakewon/bob-plugin-mdict/internal/testmdx"
)

func TestHTMLMarkdownReadsStylesBesideLinkedMDX(t *testing.T) {
	source, install := t.TempDir(), t.TempDir()
	const page = `<link rel="stylesheet" href="layout.css"><link rel="stylesheet" href="nested/extra.css"><p>Visible <span class="optional">note</span>.</p>`
	file := filepath.Join(source, "example.mdx")
	if err := testmdx.Write(file, []testmdx.Entry{{Key: "example", HTML: page}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(install, "example.mdx")); err != nil {
		t.Fatal(err)
	}
	putCSS := func(dir, css string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "layout.css"), []byte(css), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		svc, err := service.New(config.Config{DictionaryDir: install, CacheDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.Rescan(); err != nil {
			t.Fatal(err)
		}
		r, err := svc.Lookup("example", service.LookupOptions{RenderHTMLMarkdown: true})
		if err != nil || strings.TrimSpace(r.Markdown) != want {
			t.Fatalf("symlinked MDX lookup: result=%+v err=%v, want %q", r, err, want)
		}
	}
	// An unrelated directory and an unrelated file can both be linked
	// from the install directory. Neither contributes CSS to the page.
	outside := t.TempDir()
	putCSS(outside, ".optional{display:none}")
	if err := os.WriteFile(filepath.Join(outside, "extra.css"), []byte(".optional{display:none!important}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, link := range [][2]string{
		{outside, filepath.Join(install, "nested")},
		{filepath.Join(outside, "layout.css"), filepath.Join(install, "layout.css")},
	} {
		if err := os.Symlink(link[0], link[1]); err != nil {
			t.Fatal(err)
		}
	}
	check("Visible note.")
	if err := os.Remove(filepath.Join(install, "layout.css")); err != nil {
		t.Fatal(err)
	}
	putCSS(source, ".optional{display:none}")
	check("Visible .")
	// A symlink to a differently named CSS file beside the MDX target
	// is a valid install-side override.
	if err := os.WriteFile(filepath.Join(source, "other.css"), []byte(".optional{font-weight:bold}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "other.css"), filepath.Join(install, "layout.css")); err != nil {
		t.Fatal(err)
	}
	check("Visible **note**.")
}
