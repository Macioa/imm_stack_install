package install

import (
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/versions"
)

func TestDefaultBaseURLIsThisPortsRelease(t *testing.T) {
	if !strings.HasSuffix(DefaultBaseURL, "/bundles-"+versions.PortCommit()[:7]) {
		t.Fatalf("DefaultBaseURL = %s, port %s", DefaultBaseURL, versions.PortCommit())
	}
}
