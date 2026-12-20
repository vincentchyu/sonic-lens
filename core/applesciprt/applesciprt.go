package applesciprt

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	tracerName              = "sonic-lens/core/applesciprt"
	defaultAppleScriptTimeout = 3 * time.Second
)

var (
	tellFn      = runOSATell
	runScriptFn = runOSAScript
)

func runOSATell(application string, commands ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultAppleScriptTimeout)
	defer cancel()

	return runOSAScript(ctx, buildTellScript(application, commands...))
}

func runOSAScript(ctx context.Context, script string) (string, error) {
	runCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, defaultAppleScriptTimeout)
		defer cancel()
	}

	cmd := exec.CommandContext(runCtx, "osascript", "-e", script)
	cmd.WaitDelay = 500 * time.Millisecond
	output, err := cmd.CombinedOutput()
	prettyOutput := strings.TrimSpace(string(output))
	if err != nil {
		if prettyOutput != "" {
			return "", errors.New(err.Error() + ": " + prettyOutput)
		}
		return "", err
	}
	return prettyOutput, nil
}

func buildTellScript(application string, commands ...string) string {
	escapedApp := strings.ReplaceAll(application, `"`, `\"`)
	var b strings.Builder
	b.WriteString(`tell application "`)
	b.WriteString(escapedApp)
	b.WriteString("\"")
	for _, cmd := range commands {
		trimmed := strings.TrimSpace(cmd)
		if trimmed == "" {
			continue
		}
		b.WriteByte('\n')
		b.WriteString(trimmed)
	}
	b.WriteString("\nend tell")
	return b.String()
}

// Tell 通过可控超时的 osascript 向目标应用发送 AppleScript 指令。
func Tell(ctx context.Context, application string, command string) (result string, err error) {
	_, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"applescript.tell",
		trace.WithSpanKind(trace.SpanKindInternal),
	)
	span.SetAttributes(
		attribute.String("script.engine", "applescript"),
		attribute.String("script.operation", "tell"),
		attribute.String("script.application", application),
	)
	defer span.End()

	result, err = tellFn(application, command)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return result, err
	}
	return result, nil
}

// RunScript 通过可控超时的 osascript 执行完整 AppleScript 脚本。
func RunScript(ctx context.Context, script string) (string, error) {
	return runScriptFn(ctx, script)
}
