// Package module 提供模块化单体的模块生命周期协议与 facade 契约基座。
//
// IModule 是装配期协议（区别于 app 包的运行期编排）：Register 为接线相位——
// 纯登记推送、零 IO、不可取消、不会失败；Release 为释放相位——真 IO，经消费方
// 释放链带超时收口。
package module
