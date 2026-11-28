package module

import "context"

// IModule 模块生命周期协议：装配清单持有实现实例，循环装配 Register 并集中
// 挂链 Release——进清单 = 两个相位都有、都跑。
type IModule interface {
	// Register 接线相位：纯登记推送、零 IO、不可取消、不会失败。
	Register()
	// Release 释放相位：真 IO，经消费方释放链带超时收口。
	Release(ctx context.Context) error
}

// IFacade 跨模块只读契约的家族封印标记：模块根包的 IFacade 嵌入本接口 +
// 领域方法集，契约身份只能经 Facade 基座获得（防误实现/误自称）。
type IFacade interface {
	isFacade()
}

// Facade 基座：模块私有 facade struct 嵌入后即获得家族身份。
type Facade struct{}

func (Facade) isFacade() {}
