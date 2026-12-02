package app

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// drainFailureForTest 排空故障通道（包级状态复跑复位：上游用例可能残留故障）。
func drainFailureForTest() {
	select {
	case <-failureCh:
	default:
	}
}

// TestRun_ReportFailure_ReturnsError 运行期故障上报触发优雅关闭并使 Run
// 返回错误（故障不静默：调用方据此非零退出）。
func TestRun_ReportFailure_ReturnsError(t *testing.T) {
	drainFailureForTest()
	t.Cleanup(drainFailureForTest)

	shutdownCalled := make(chan struct{})
	first := &trackableApp{
		shutdownHook: func() { close(shutdownCalled) },
	}

	m := NewManager(WithApp(first))

	errCh := make(chan error, 1)
	go func() { errCh <- m.Run(context.Background()) }()

	time.Sleep(200 * time.Millisecond)
	ReportFailure(errors.New("boom: runtime failure"))

	select {
	case err := <-errCh:
		require.Error(t, err, "故障上报后 Run 应返回错误（非静默退出）")
		assert.Contains(t, err.Error(), "boom", "返回错误应携带故障原因")
	case <-time.After(5 * time.Second):
		t.Fatal("Run 未在故障上报后返回")
	}

	select {
	case <-shutdownCalled:
		// 故障路径同样走优雅关闭（资源释放不因故障跳过）
	case <-time.After(2 * time.Second):
		t.Fatal("故障路径应走优雅关闭（app 的 Shutdown 被调用）")
	}
}

// TestReportFailure_NonBlocking 故障通道缓冲满时上报直接丢弃、不阻塞调用方
// （多故障并发时第一个生效即可）。
func TestReportFailure_NonBlocking(t *testing.T) {
	drainFailureForTest()
	t.Cleanup(drainFailureForTest)

	done := make(chan struct{})
	go func() {
		defer close(done)
		ReportFailure(errors.New("first"))
		ReportFailure(errors.New("second")) // 缓冲满：丢弃，不阻塞
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("第二次上报不得阻塞（缓冲满应丢弃）")
	}
}

// TestRunDrainsFailureChannelOnStart 下一次 Run 起跑时清上一生命周期残留
// 故障（shutdown 期间/返回后上报的错误不得被误消费——共享库形态下同进程
// 可能多次 Run；真实故障最早发生在 apps Start 之后，起跑排水窗口安全）。
func TestRunDrainsFailureChannelOnStart(t *testing.T) {
	drainFailureForTest()
	t.Cleanup(drainFailureForTest)

	// Run#1 正常信号退出后，人为制造残留（模拟 shutdown 窗口内的第二故障）
	m1 := NewManager(WithApp(&trackableApp{}))
	done1 := make(chan error, 1)
	go func() { done1 <- m1.Run(context.Background()) }()
	time.Sleep(100 * time.Millisecond)
	p, _ := os.FindProcess(os.Getpid())
	_ = p.Signal(os.Interrupt)
	require.NoError(t, <-done1)
	ReportFailure(errors.New("stale residue from previous lifecycle"))

	// Run#2：不得消费残留（应等真信号、正常退 nil）
	m2 := NewManager(WithApp(&trackableApp{}))
	done2 := make(chan error, 1)
	go func() { done2 <- m2.Run(context.Background()) }()
	time.Sleep(100 * time.Millisecond)
	_ = p.Signal(os.Interrupt)

	select {
	case err := <-done2:
		require.NoError(t, err, "下一次 Run 不得被上一生命周期的残留故障触发")
	case <-time.After(5 * time.Second):
		t.Fatal("Run#2 未在信号后返回")
	}
}
