package logger

import (
	"bufio"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gomooth/framework/logger/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestNewConsoleLogger(t *testing.T) {
	l := NewConsoleLogger()
	assert.NotNil(t, l)
}

func TestNewFileLogger(t *testing.T) {
	tmpDir := t.TempDir()
	l := NewFileLogger(tmpDir)
	assert.NotNil(t, l)

	// 写入日志，验证文件生成
	l.Info("test file logger message")

	// 检查目录下有日志文件
	entries, err := os.ReadDir(tmpDir)
	assert.NoError(t, err)
	assert.NotEmpty(t, entries, "log directory should contain files")
}

func TestNewFileLogger_WithOptions(t *testing.T) {
	tmpDir := t.TempDir()
	l := NewFileLogger(tmpDir,
		WithLevel(types.DebugLevel),
		WithFormat(types.LogFormatJson),
		WithStack(types.DailyStack),
		WithStdPrint(false),
	)
	assert.NotNil(t, l)
	l.Debug("debug message should be visible")
}

func TestSetDefault(t *testing.T) {
	original := slog.Default()

	l := NewConsoleLogger()
	SetDefault(l)
	assert.Equal(t, l, slog.Default())

	// 恢复原始默认值
	slog.SetDefault(original)
}

func TestSetDefault_NilNoPanic(t *testing.T) {
	original := slog.Default()

	// nil 不应 panic，也不应改变默认值
	SetDefault(nil)
	assert.Equal(t, original, slog.Default())
}

func TestWithLevelString(t *testing.T) {
	tests := []struct {
		input    string
		expected types.Level
	}{
		{"debug", types.DebugLevel},
		{"info", types.InfoLevel},
		{"warn", types.WarnLevel},
		{"warning", types.WarnLevel},
		{"error", types.ErrorLevel},
		{"", types.InfoLevel},
		{"unknown", types.InfoLevel},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			opt := types.DefaultOption()
			WithLevelString(tt.input)(opt)
			assert.Equal(t, tt.expected, opt.Level)
		})
	}
}

func TestNewFileLogger_DailyStack(t *testing.T) {
	tmpDir := t.TempDir()
	l := NewFileLogger(tmpDir, WithStack(types.DailyStack))
	assert.NotNil(t, l)
	l.Info("daily stack log")

	// 验证日志文件存在
	matches, _ := filepath.Glob(filepath.Join(tmpDir, "*.log"))
	assert.NotEmpty(t, matches, "should create daily log file")
}

func TestNewConsoleLogger_WithSampling(t *testing.T) {
	l := NewConsoleLogger(
		WithLevel(types.DebugLevel),
		WithSampling(types.SamplingConfig{
			LevelRates: map[slog.Level]float64{
				slog.LevelDebug: 5.0,
			},
		}),
	)
	assert.NotNil(t, l)
	// 不 panic 即可
	l.Debug("sampling test message")
}

func TestNewFileLogger_WithSampling(t *testing.T) {
	tmpDir := t.TempDir()
	l := NewFileLogger(tmpDir,
		WithLevel(types.InfoLevel),
		WithFormat(types.LogFormatJson),
		WithSampling(types.SamplingConfig{
			LevelRates: map[slog.Level]float64{
				slog.LevelInfo: 10.0,
			},
			BurstMultiplier: 2.0,
		}),
	)
	assert.NotNil(t, l)
	l.Info("sampling file log test")
}

// captureStdout 把 os.Stdout 换成管道，返回读出全部输出的函数（调用即恢复原 stdout）。
// 控制台日志器在构造期捕获 os.Stdout——必须先换管道再构造日志器。
func captureStdout(t *testing.T) func() string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	assert.NoError(t, err)

	os.Stdout = w

	// 后台协程持续读管道，避免输出超过管道缓冲时写端阻塞
	var sb strings.Builder
	var scanErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			sb.WriteString(scanner.Text())
			sb.WriteString("\n")
		}
		scanErr = scanner.Err()
	}()

	t.Cleanup(func() {
		os.Stdout = orig
		// 未走到 out() 时也关闭写端，读协程拿到 EOF 不悬挂；随后回收读端 fd
		_ = w.Close()
		<-done
		_ = r.Close()
	})

	return func() string {
		_ = w.Close() // 关闭写端，读端读到 EOF 结束
		<-done
		os.Stdout = orig
		assert.NoError(t, scanErr)
		return sb.String()
	}
}

func TestNewConsoleLogger_FormatJSON(t *testing.T) {
	out := captureStdout(t)
	l := NewConsoleLogger(WithFormat(types.LogFormatJson))
	l.Info("console json probe", "k", "v")
	var hit map[string]any
	assert.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(out())), &hit))
	assert.Equal(t, "console json probe", hit["msg"])
	assert.Equal(t, "v", hit["k"])
}

func TestNewConsoleLogger_FormatTextDefault(t *testing.T) {
	tests := []struct {
		format string
	}{
		{""},
		{"yaml"},
	}

	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			out := captureStdout(t)
			NewConsoleLogger(WithFormatString(tt.format)).Info("console text probe")
			assert.True(t, strings.HasPrefix(out(), "time="))
		})
	}
}
