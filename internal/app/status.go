package app

import (
	"context"
	"fmt"
	"time"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/state"
)

// controllerProbeTimeout 是 status 探测 controller 的超时（短超时，避免拖慢人工排查）。
const controllerProbeTimeout = 2 * time.Second

// StatusReport 是 `mirage status` 的完整结果。
type StatusReport struct {
	State             *state.State
	StatePath         string
	LivePath          string
	ControllerAddress string
	ControllerOnline  bool
	ControllerVersion string
	ProbeError        string
}

// Status 读取本地 state.json 并尝试探测 controller 是否在线。
// state.json 不存在时返回空状态（schema 正确）；controller 探测失败只记录，不报错。
func Status(ctx context.Context, set *config.Set) (*StatusReport, error) {
	stateDir := set.Sources.State.Dir
	st, err := state.Load(stateDir)
	if err != nil {
		return nil, fmt.Errorf("读取状态 %s: %w", state.StatePath(stateDir), err)
	}
	rep := &StatusReport{
		State:     st,
		StatePath: state.StatePath(stateDir),
		LivePath:  set.Sources.Mihomo.ConfigPath,
	}

	address, secret, ok := controllerFromFile(rep.LivePath)
	if !ok {
		return rep, nil
	}
	rep.ControllerAddress = address

	ctrl := deploy.NewController(address, secret, nil, controllerProbeTimeout)
	probeCtx, cancel := context.WithTimeout(ctx, controllerProbeTimeout)
	defer cancel()
	version, err := ctrl.Version(probeCtx)
	if err != nil {
		rep.ProbeError = err.Error()
		return rep, nil
	}
	rep.ControllerOnline = true
	rep.ControllerVersion = version
	return rep, nil
}
