package admin

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildMBArtistSearchQuery(t *testing.T) {
	require.Equal(
		t,
		`artist:"Yorushika" OR alias:"Yorushika" OR sortname:"Yorushika"`,
		buildMBArtistSearchQuery(" Yorushika "),
	)
	require.Equal(
		t,
		`artist:"A \"B\"" OR alias:"A \"B\"" OR sortname:"A \"B\""`,
		buildMBArtistSearchQuery(`A "B"`),
	)
}
