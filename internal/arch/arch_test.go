// Package arch — mimari kontrat testleri.
//
// Go'da import-linter yok; aynı işi derleme zamanı testiyle yapıyoruz.
// Bu test, denetimde bulunan "domain içinde framework importu" ve
// "bağlamlar arası senkron import" hatalarının tekrarını engeller.
//
// Kural ihlali = test kırmızı = PR birleşmez.
package arch_test

import (
	"go/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modulePrefix = "github.com/cryptrx/bit"

// sharedKernel — domain/application katmanlarının kullanmasına İZİN VERİLEN tek
// dış paket. Sadece tip ve arayüz içerir (stdlib dışında import yok); bu yüzden
// katman saflığını bozmaz. Bkz. internal/platform/events.
var sharedKernel = map[string]bool{
	modulePrefix + "/internal/platform/events": true,
}

func TestDomainLayerIsPure(t *testing.T) {
	t.Parallel()
	for _, p := range findPackages(t, "domain") {
		ownCtx := contextOf(p.importPath)
		for _, imp := range p.Info.Imports {
			if isStdlib(imp) {
				continue
			}
			// Aynı bağlamın domain paketi serbest
			if strings.HasPrefix(imp, ownCtx+"/domain") {
				continue
			}
			if sharedKernel[imp] {
				continue
			}
			t.Errorf("%s: domain katmanı dış paket import edemez → %q", p.importPath, imp)
		}
	}
}

func TestApplicationLayerImportsOnlyDomain(t *testing.T) {
	t.Parallel()
	for _, p := range findPackages(t, "application") {
		ownCtx := contextOf(p.importPath)
		for _, imp := range p.Info.Imports {
			if isStdlib(imp) {
				continue
			}
			if strings.HasPrefix(imp, ownCtx+"/domain") ||
				strings.HasPrefix(imp, ownCtx+"/application") {
				continue
			}
			if sharedKernel[imp] {
				continue
			}
			t.Errorf("%s: application yalnız domain import edebilir → %q", p.importPath, imp)
		}
	}
}

func TestContextsDoNotImportEachOther(t *testing.T) {
	t.Parallel()
	for _, p := range findPackages(t, "") {
		own := contextName(p.importPath)
		if own == "" {
			continue
		}
		for _, imp := range p.Info.Imports {
			other := contextName(imp)
			if other == "" || other == own {
				continue
			}
			t.Errorf("%s: başka bağlamı senkron import ediyor → %q (olay/port kullan)",
				p.importPath, imp)
		}
	}
}

// --- yardımcılar ---

type pkgInfo struct {
	importPath string
	Info       *build.Package
}

// findPackages — contexts ağacındaki TÜM Go paketlerini (iç içe dahil) bulur.
// suffix: katman adı ("domain", "application", ...) veya "" (hepsi).
func findPackages(t *testing.T, suffix string) []pkgInfo {
	t.Helper()
	root := contextsRoot(t)
	ctx := build.Default
	var out []pkgInfo
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			return nil
		}
		// contexts/<ctx>/<layer>/... — katman segmenti
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		segs := strings.Split(filepath.ToSlash(rel), "/")
		if len(segs) < 2 {
			return nil
		}
		layer := segs[1]
		if suffix != "" && layer != suffix {
			return nil
		}
		info, impErr := ctx.ImportDir(path, 0)
		if impErr != nil {
			// .go dosyası olmayan klasör: beklenen durum, devam et
			if strings.Contains(impErr.Error(), "no Go files") || strings.Contains(impErr.Error(), "no buildable Go source files") {
				return filepath.SkipDir // Go paketi değil
			}
			return impErr
		}
		out = append(out, pkgInfo{importPath: toImportPath(t, path), Info: info})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func contextsRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", "..", "internal", "contexts"))
}

func toImportPath(t *testing.T, dir string) string {
	t.Helper()
	repoRoot := repoRootOf(t)
	rel, err := filepath.Rel(repoRoot, dir)
	if err != nil {
		t.Fatal(err)
	}
	return modulePrefix + "/" + filepath.ToSlash(rel)
}

func repoRootOf(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd() // internal/arch
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func contextOf(importPath string) string {
	const marker = "/internal/contexts/"
	idx := strings.Index(importPath, marker)
	if idx < 0 {
		return ""
	}
	rest := importPath[idx+len(marker):]
	parts := strings.Split(rest, "/")
	if len(parts) == 0 {
		return ""
	}
	return importPath[:idx+len(marker)+len(parts[0])]
}

func contextName(importPath string) string {
	const marker = "/internal/contexts/"
	idx := strings.Index(importPath, marker)
	if idx < 0 {
		return ""
	}
	rest := importPath[idx+len(marker):]
	if i := strings.Index(rest, "/"); i > 0 {
		return rest[:i]
	}
	return rest
}

func isStdlib(importPath string) bool {
	first := strings.SplitN(importPath, "/", 2)[0]
	return !strings.Contains(first, ".")
}
