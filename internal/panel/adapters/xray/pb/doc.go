// Package pb 是 Xray stats gRPC 的最小生成绑定，仅在 `xray` build tag 下编译。
//
// 协议定义见 api/xray/stats/v1/stats.proto（与 Xray-core API wire-compatible）。
// 无 xray tag 时本包只包含本文件（不引入 grpc/protobuf 依赖）。
package pb
