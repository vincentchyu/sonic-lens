package applesciprt

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildTellScript(t *testing.T) {
	got := buildTellScript("Audirvana Studio", "set x to 1\nreturn x")
	want := "tell application \"Audirvana Studio\"\nset x to 1\nreturn x\nend tell"
	assert.Equal(t, want, got)
}
