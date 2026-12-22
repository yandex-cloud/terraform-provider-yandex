package testhelpers

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

var (
	vcrTest       func(*testing.T, resource.TestCase)
	vcrRandString func(*testing.T, int) string
	vcrSkip       func(*testing.T)
)

func acceptanceReplayEnabled(t *testing.T) bool {
	t.Helper()
	if AcceptanceReplayMode() == "" {
		return false
	}
	if vcrTest == nil {
		t.Fatal("Acceptance Record/Replay requires the internal overlay")
	}
	return true
}

// VcrTest runs a Terraform acceptance case.
func VcrTest(t *testing.T, c resource.TestCase) {
	t.Helper()
	if acceptanceReplayEnabled(t) {
		vcrTest(t, c)
		return
	}
	resource.Test(t, c)
}

// RandString returns a random string, using the session's seed during Record and Replay.
func RandString(t *testing.T, n int) string {
	t.Helper()
	if acceptanceReplayEnabled(t) {
		return vcrRandString(t, n)
	}
	return acctest.RandString(n)
}

// SkipIfVcr skips the current test during Record or Replay.
func SkipIfVcr(t *testing.T) {
	t.Helper()
	if acceptanceReplayEnabled(t) {
		vcrSkip(t)
	}
}
