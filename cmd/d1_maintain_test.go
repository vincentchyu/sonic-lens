package cmd

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewD1MaintainCommandFlagsAndMutualExclusion(t *testing.T) {
	command := NewD1MaintainCommand()
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	command.SetArgs([]string{"--prune-indexes", "--dedup-play-records"})

	err := command.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "互斥")
}
