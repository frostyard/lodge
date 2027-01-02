package lodge_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

func bashOffer(t *testing.T, h *home) *lodge.BashOffer {
	t.Helper()
	offer, err := h.BashAdditions(t.Context())
	if err != nil || offer == nil {
		t.Fatalf("BashAdditions: got %v, %v; want a preview", offer, err)
	}
	return offer
}

func TestBashAdditionsAppendOnlyTheShownBlockAndSeedUnusedFiles(t *testing.T) {
	h := setUp(t)
	h.appendTo(".bashrc", "# end without a newline")
	h.write(functionsBash, "# my own functions\n")
	old, before := h.read(".bashrc"), h.everything()
	offer := bashOffer(t, h)
	if h.everything() != before || strings.Contains(offer.Text(), functionsBash) {
		t.Fatal("preview changed the home or included an occupied slot")
	}
	if _, err := h.AddBashAdditions(t.Context(), offer); err != nil {
		t.Fatal(err)
	}
	if got := h.read(".bashrc"); got != old+offer.Text() || !strings.HasPrefix(offer.Text(), "\n\n# Begin Lodge Bash additions\n") {
		t.Fatalf("the append differed from the preview: %q", got)
	}
	if h.read(functionsBash) != "# my own functions\n" {
		t.Fatal("an occupied file changed")
	}
	for _, rel := range []string{envBash, aliasesBash} {
		mustContain(t, rel, h.read(rel), "Do not put secrets here")
	}
	if err := os.Remove(h.dir + "/" + envBash); err != nil {
		t.Fatal(err)
	}
	if offer, err := h.BashAdditions(t.Context()); err != nil || offer != nil {
		t.Fatalf("a deleted slot got another offer: %v, %v", offer, err)
	}
}

func TestBashAdditionsRefuseAnUnknownKeyAddedAfterPreview(t *testing.T) {
	h := setUp(t)
	offer := bashOffer(t, h)
	h.appendTo(".local/share/chezmoi/.lodge.toml", "future = 1\n")
	before := h.everything()
	for _, c := range []*lodge.Client{h.Client, h.dry()} {
		var unknown *lodge.UnknownSettingError
		if _, err := c.AddBashAdditions(t.Context(), offer); !errors.As(err, &unknown) || !strings.Contains(err.Error(), "future") {
			t.Fatalf("got %v, want an unknown setting error naming future", err)
		}
		if h.everything() != before {
			t.Fatal("the refusal changed the home or setup repo")
		}
	}
}

func TestBashAdditionsRefuseAnIgnoreRuleAddedAfterPreview(t *testing.T) {
	h := setUp(t)
	offer := bashOffer(t, h)
	h.write(".local/share/chezmoi/.git/info/exclude", "*.bash\n")
	before := h.everything()
	for _, c := range []*lodge.Client{h.Client, h.dry()} {
		var ignored *lodge.IgnoredWriteError
		if _, err := c.AddBashAdditions(t.Context(), offer); !errors.As(err, &ignored) || !strings.Contains(err.Error(), "env.bash") {
			t.Fatalf("got %v, want an ignore refusal naming env.bash", err)
		}
		if h.everything() != before {
			t.Fatal("the refusal changed the home")
		}
	}
}

func TestBashAdditionsRefuseChangedStartupFileOrSlots(t *testing.T) {
	for _, rel := range []string{".bashrc", aliasesBash} {
		t.Run(rel, func(t *testing.T) {
			h := setUp(t)
			offer := bashOffer(t, h)
			h.write(rel, "# arrived after the offer\n")
			before := h.everything()
			if _, err := h.AddBashAdditions(t.Context(), offer); err == nil || h.everything() != before {
				t.Fatalf("stale offer was not refused without writes: %v", err)
			}
		})
	}
}

func TestBashAdditionsChecksTheSourceNameForAnExistingDirectory(t *testing.T) {
	h := setUp(t)
	for _, dir := range []string{".config/lodge-user", starterDir} {
		if err := os.Mkdir(h.dir+"/"+dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(h.dir+"/"+dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.write(".local/share/chezmoi/.git/info/exclude", "/dot_config/lodge-user/bash/*env.bash\n")
	before := h.everything()
	var ignored *lodge.IgnoredWriteError
	if _, err := h.AddBashAdditions(t.Context(), bashOffer(t, h)); !errors.As(err, &ignored) || h.everything() != before {
		t.Fatalf("got %v, want an ignore refusal without writes", err)
	}
}

func TestBashAdditionsDoNotCreateAMissingSetupLock(t *testing.T) {
	h := setUp(t)
	path := h.dir + "/.local/state/lodge/lock"
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := h.AddBashAdditions(t.Context(), bashOffer(t, h)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Bash additions created a setup lock: %v", err)
	}
}
