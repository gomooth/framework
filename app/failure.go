package app

import "log/slog"

// failureCh 运行期故障通道（缓冲 1：并发多故障时第一个生效，其余丢弃——
// 进程已在关闭路径上，后续故障不再改变结局）。
var failureCh = make(chan error, 1)

// ReportFailure 上报运行期致命错误：触发 manager 的优雅关闭链（逆序
// Shutdown 释放资源），Run 返回该错误（调用方据此非零退出——崩溃探测
// systemd/k8s 依赖退出码）。非阻塞：通道已满（已有故障在处理）时直接丢弃。
// 替代自发 SIGTERM 形态：不经信号即可靠送达 manager（信号 handler 注册
// 时序竞态消解）。
func ReportFailure(err error) {
	if err == nil {
		return
	}
	slog.Error("app failure reported", slog.String("component", "app"), slog.String("error", err.Error()))
	select {
	case failureCh <- err:
	default:
		// 已有故障在处理：丢弃，不阻塞上报方
	}
}
