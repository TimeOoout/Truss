// 本文件（plugin_store.go）：Host 安装/卸载注册表装饰器（日志、激活状态、reload 挂钩）。
//
// LoggedStore 不直接认识 app stack：reload 与 stopPlugin 由构造时注入的端口提供。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"sync"

	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/internal/support/logging"
)

// LoggedStore decorates a plugin registry with event logging, activation tracking and reload hooks.
type LoggedStore struct {
	Reg        *registry.Registry
	Log        *logging.Logger
	Reload     func(context.Context) error
	StopPlugin func(recordID string)

	actMu  sync.Mutex
	actErr error
}

// NewLoggedStore constructs the install/uninstall store decorator.
func NewLoggedStore(reg *registry.Registry, log *logging.Logger, reload func(context.Context) error, stopPlugin func(string)) *LoggedStore {
	return &LoggedStore{Reg: reg, Log: log, Reload: reload, StopPlugin: stopPlugin}
}

// LastActivation 返回最近一次安装/卸载后的激活结果。
func (s *LoggedStore) LastActivation() error {
	s.actMu.Lock()
	defer s.actMu.Unlock()
	return s.actErr
}

func (s *LoggedStore) setActivation(err error) {
	s.actMu.Lock()
	s.actErr = err
	s.actMu.Unlock()
}

func (s *LoggedStore) reload() error {
	if s.Reload == nil {
		return nil
	}
	return s.Reload(context.WithoutCancel(context.Background()))
}

// List returns registry records.
func (s *LoggedStore) List() []registry.Record { return s.Reg.List() }

// UninstallPurge 供页面上的"同时删除数据"走这条。
func (s *LoggedStore) UninstallPurge(id string) error {
	if s.StopPlugin != nil {
		s.StopPlugin(id)
	}
	if err := s.Reg.UninstallPurge(id); err != nil {
		s.Log.Error("plugin.purge.failed", map[string]any{"id": id, "error": err.Error()})
		return err
	}
	s.Log.Info("plugin.purged", map[string]any{"id": id})
	if err := s.reload(); err != nil {
		s.Log.Error("plugin.deactivate.failed", map[string]any{"error": err.Error()})
		s.setActivation(err)
	}
	return nil
}

// ManifestJSON 供演示页查看插件清单原文。
func (s *LoggedStore) ManifestJSON(id string) ([]byte, error) { return s.Reg.ManifestJSON(id) }

// InstallZip installs a package, logs records, and reloads the runtime.
func (s *LoggedStore) InstallZip(raw []byte) ([]registry.Record, error) {
	recs, err := s.Reg.InstallZip(raw)
	if err != nil {
		s.Log.Error("plugin.install.failed", map[string]any{"error": err.Error()})
		return nil, err
	}
	for _, rec := range recs {
		s.Log.Info("plugin.installed", map[string]any{
			"id": rec.ID, "name": rec.Name, "version": rec.Version, "hash": rec.Hash,
		})
	}
	// 装完立刻重建运行时：新插件要能启动、能力要生效（CR-051）。
	if err := s.reload(); err != nil {
		s.Log.Error("plugin.activate.failed", map[string]any{"error": err.Error()})
		s.setActivation(err)
	} else {
		s.setActivation(nil)
	}
	return recs, nil
}

// Uninstall removes a plugin, logs, and reloads the runtime.
func (s *LoggedStore) Uninstall(id string) error {
	if s.StopPlugin != nil {
		s.StopPlugin(id)
	}
	if err := s.Reg.Uninstall(id); err != nil {
		s.Log.Error("plugin.uninstall.failed", map[string]any{"id": id, "error": err.Error()})
		return err
	}
	s.Log.Info("plugin.uninstalled", map[string]any{"id": id})
	// 卸载后重建：撤销旧令牌、移除能力授权（CR-051）。
	if err := s.reload(); err != nil {
		s.Log.Error("plugin.deactivate.failed", map[string]any{"error": err.Error()})
		s.setActivation(err)
	} else {
		s.setActivation(nil)
	}
	return nil
}
