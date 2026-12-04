package cli

// 退出码定义，与 docs/design.md §13 保持一致。
const (
	// ExitOK 成功，或内容未变化（no-op）。
	ExitOK = 0
	// ExitUsage 参数/用法错误。
	ExitUsage = 64
	// ExitDataErr 本地输入（sources/overlay/patches）不合法。
	ExitDataErr = 65
	// ExitUnavailable 订阅源不可用/认证失败/上游内容不可解析。
	ExitUnavailable = 69
	// ExitSoftware 内部错误，或回滚失败需人工介入。
	ExitSoftware = 70
	// ExitOSErr 环境问题（mihomo 缺失、目录不存在等）。
	ExitOSErr = 71
	// ExitIOErr 本地读写/rename/fsync 失败。
	ExitIOErr = 74
	// ExitTempFail 临时失败（网络/controller 不可达/重载失败已回滚/锁占用）。
	ExitTempFail = 75
	// ExitConfig 候选配置被本地检查或 mihomo -t 拒绝；live 未被替换。
	ExitConfig = 78
)
