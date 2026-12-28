package exporter

import (
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
)

func TestDelegateContextWarnings(t *testing.T) {
	got := delegateContextWarnings([]ExportDelegate{
		{harness: &harness.Harness{Name: "named"}, context: "small"},
		{harness: &harness.Harness{Name: "quiet"}},
	})
	if len(got) != 1 || !strings.Contains(got[0].Message, "named") {
		t.Errorf("warnings = %+v", got)
	}
}
