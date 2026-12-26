// internal/input/backend.go
package input

import "scrmux/sdriver"

// Backend 抽象目标设备的输入模拟器（Switch 2 手柄、PC 键鼠/手写笔或空实现）。
type Backend interface {
	HandleEvent(e sdriver.Event) error
	Reset()
	Close() error
}

// NopBackend 用于 View Only 模式或硬件初始化失败时的安全兜底。
type NopBackend struct{}

func (NopBackend) HandleEvent(sdriver.Event) error { return nil }
func (NopBackend) Reset()                          {}
func (NopBackend) Close() error                    { return nil }
