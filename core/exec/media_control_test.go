package exec

import (
	"context"
	"errors"
	"testing"

	"encoding/json/v2"
)

func TestMediaControlArtworkDataUnmarshalBase64(t *testing.T) {
	var info MediaControlNowPlayingInfo
	payload := []byte(`{"artworkData":"aGVsbG8="}`)
	if err := json.Unmarshal(payload, &info); err != nil {
		t.Fatalf("json.Unmarshal returned error: %v", err)
	}

	if got := string(info.ArtworkData); got != "hello" {
		t.Fatalf("expected decoded artwork data, got %q", got)
	}
}

func TestMediaControlArtworkDataUnmarshalPlainString(t *testing.T) {
	var info MediaControlNowPlayingInfo
	payload := []byte(`{"artworkData":"not-base64-artwork"}`)
	if err := json.Unmarshal(payload, &info); err != nil {
		t.Fatalf("json.Unmarshal returned error: %v", err)
	}

	if got := string(info.ArtworkData); got != "not-base64-artwork" {
		t.Fatalf("expected raw artwork data fallback, got %q", got)
	}
}

func TestControlMediaControl(t *testing.T) {
	orig := runMediaControlCommandFn
	t.Cleanup(func() { runMediaControlCommandFn = orig })

	var gotCmd string
	var gotArgs []string
	runMediaControlCommandFn = func(ctx context.Context, command string, args ...string) (string, error) {
		gotCmd = command
		gotArgs = args
		return "", nil
	}

	if err := ControlMediaControl(t.Context(), MediaControlPause); err != nil {
		t.Fatalf("ControlMediaControl unexpected error: %v", err)
	}
	if gotCmd != MediaControlCmd || len(gotArgs) != 1 || gotArgs[0] != MediaControlPause {
		t.Fatalf("unexpected command call: %s %v", gotCmd, gotArgs)
	}

	wantErr := errors.New("cli failed")
	runMediaControlCommandFn = func(ctx context.Context, command string, args ...string) (string, error) {
		return "", wantErr
	}
	if err := ControlMediaControl(t.Context(), MediaControlPlay); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}
