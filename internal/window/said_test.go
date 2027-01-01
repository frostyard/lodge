package window

import (
	"testing"

	"github.com/frostyard/lodge/lodge"
)

func TestApplyReportsFilesStillDifferent(t *testing.T) {
	for _, tc := range []struct {
		name string
		res  lodge.Result
		want string
	}{
		{"unsaved", lodge.Result{Unsaved: []string{".bashrc"}}, "This computer still differs from your setup."},
		{"missing", lodge.Result{Missing: []string{".gitconfig"}}, "This computer still differs from your setup."},
		{"unsaved dry run", lodge.Result{DryRun: true, Unsaved: []string{".bashrc"}}, "This computer would still differ from your setup."},
		{"missing dry run", lodge.Result{DryRun: true, Missing: []string{".gitconfig"}}, "This computer would still differ from your setup."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := applySaid(&tc.res); got != tc.want {
				t.Errorf("apply message = %q, want %q", got, tc.want)
			}
		})
	}
}
