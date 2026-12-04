package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/fsutil"
	"github.com/cmsolcn/mirage/internal/state"
)

// RollbackReport 是 `mirage rollback` 的结果。
type RollbackReport struct {
	LivePath          string
	LastGoodPath      string
	ControllerAddress string
	Bytes             int
}

// Rollback 用 last-good.yaml 覆盖 live 并热重载（design §8.2/§8.3），成功后更新 state。
// 失败语义：last-good 缺失 → ErrNotExist（71）；last-good 不可用/缺 controller → ErrConfig（65）；
// 写入或重载失败 → deploy.ErrRollback（70），此时 live 可能已被覆盖，需要人工检查。
func Rollback(ctx context.Context, set *config.Set) (*RollbackReport, error) {
	livePath := set.Sources.Mihomo.ConfigPath
	stateDir := set.Sources.State.Dir
	lastGoodPath := state.LastGoodPath(stateDir)

	lastGood, err := os.ReadFile(lastGoodPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: 没有可用的 last-good（%s），无法回滚", ErrNotExist, lastGoodPath)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: 读取 last-good: %v", ErrIO, err)
	}

	var doc map[string]any
	if err := yaml.Unmarshal(lastGood, &doc); err != nil || len(doc) == 0 {
		return nil, fmt.Errorf("%w: last-good 不是合法 YAML: %v", ErrConfig, err)
	}
	address, secret, ok := controllerFromDoc(doc)
	if !ok {
		return nil, fmt.Errorf("%w: last-good 中缺少 external-controller，无法热重载", ErrConfig)
	}

	ctrl := deploy.NewController(address, secret, nil, time.Duration(set.Sources.Reload.Timeout))
	if err := deploy.Rollback(ctx, ctrl, livePath, lastGoodPath, fsutil.Options{
		Mode:  0o640,
		Group: set.Sources.Mihomo.Group,
	}); err != nil {
		return nil, err
	}

	st, loadErr := state.Load(stateDir)
	if loadErr != nil {
		st = &state.State{Schema: state.Schema}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	st.LastAttemptAt = now
	st.LastSuccessAt = now
	st.LastResult = state.ResultRolledBack
	st.LastError = ""
	st.LastConfigSHA256 = shaHex(lastGood)
	st.LastGoodSHA256 = shaHex(lastGood)
	st.ReloadPending = false
	if err := st.Save(stateDir); err != nil {
		return nil, fmt.Errorf("%w: 更新状态: %v", ErrIO, err)
	}

	return &RollbackReport{
		LivePath:          livePath,
		LastGoodPath:      lastGoodPath,
		ControllerAddress: address,
		Bytes:             len(lastGood),
	}, nil
}
