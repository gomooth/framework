package module

import "context"

// stubModule 编译期断言协议可被外部实现（接口闭合、签名冻结）。
type stubModule struct{}

func (stubModule) Register()                       {}
func (stubModule) Release(_ context.Context) error { return nil }

var _ IModule = stubModule{}

// stubFacade 断言封印机制：身份只能经 Facade 基座获得（外部类型无法
// 自行实现 isFacade——私有方法封印，spec §3.4）。
type stubFacade struct{ Facade }

var _ IFacade = stubFacade{}
var _ IFacade = Facade{}
