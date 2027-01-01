package window

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain gives the tests a cache folder of their own. A window that
// draws makes MyGo write frostui's two font files into the cache folder
// of the person who runs it (os.UserCacheDir), and fontconfig keeps its
// cache there too: without this, a test would write both into the
// developer's ~/.cache.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lodge-window-cache-")
	if err == nil {
		err = os.Setenv("XDG_CACHE_HOME", dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lodge: no cache folder for the tests:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// TestDrawingWritesIntoTheTestsOwnCache draws a window: the fonts that
// MyGo keeps for it are in the cache folder of the tests, which is not in
// the developer's home.
func TestDrawingWritesIntoTheTestsOwnCache(t *testing.T) {
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(home, cache); err != nil || !strings.HasPrefix(rel, "..") {
		t.Fatalf("the tests' cache folder %s is in the home directory %s", cache, home)
	}
	p := newPerson(t)
	p.look()
	p.window()
	fonts, err := filepath.Glob(filepath.Join(cache, "mygo", "fonts", "*.font"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fonts) == 0 {
		t.Errorf("a window drew and %s holds no font: MyGo writes them somewhere else", filepath.Join(cache, "mygo", "fonts"))
	}
}
