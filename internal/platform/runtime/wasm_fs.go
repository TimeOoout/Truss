// 本文件（wasm_fs.go）：runtime.Wasm 的句柄式只读文件表（fs.open/fs.read/fs.close）。
//
// 句柄表属于单个 wasm 实例（map[handle]fileHandle，openedBy=当前插件名），所以插件之间、实例之间
// 不能互用。打开走 capability.Host.OpenFile（路径/逻辑根/白名单/审计），读取直接用已打开文件
// ReadAt 分块；单次读取上限在执行前检查，总量配额由 capability.OpenedFile.ReadAt 累计。
// 超时 / Stop / 实例退出都会经 closeAllHandles 清空并关闭。
//
// truss: v2.3.0-alpha
package runtime

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

// WasmFile 是句柄表持有的只读文件（capability.OpenedFile 实现）。
type WasmFile interface {
	ReadAt(p []byte, off int64) (int, error)
	Close() error
}

// fileHandle 是一个 wasm 实例内的打开文件；owner/openedBy 把它绑定到本次实例与当前插件。
type fileHandle struct {
	id       uint64
	path     string
	openedBy string
	mode     string
	owner    *Wasm
	file     WasmFile
}

// execCapability 分发 wasm 能力桥请求：新 fs.open/fs.read(handle)/fs.close 在运行时处理，
// 旧 fs.read(path)/write/stat/list 与其它能力仍交给 WasmConfig.Capability。
func (w *Wasm) execCapability(ctx context.Context, capName string, args map[string]string) (any, error) {
	switch capName {
	case "fs.open":
		return w.openHandle(ctx, args)
	case "fs.close":
		return w.closeHandle(args)
	case "fs.read":
		if _, ok := args["handle"]; ok {
			return w.readHandle(args)
		}
	}
	if w.cfg.Capability == nil {
		return nil, errors.New("wasm 能力网关未接入")
	}
	return w.cfg.Capability(ctx, capName, args)
}

func parseHandleArg(args map[string]string) (uint64, error) {
	raw := strings.TrimSpace(args["handle"])
	if raw == "" {
		return 0, errors.New("runtime: fs 请求缺少 handle")
	}
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("runtime: fs 请求的 handle 非法: %q", raw)
	}
	return id, nil
}

func parseReadIntArg(args map[string]string, name string) (int64, error) {
	raw, ok := args[name]
	if !ok || strings.TrimSpace(raw) == "" {
		return 0, fmt.Errorf("runtime: fs.read 缺少 %s", name)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("runtime: fs.read 的 %s 非法: %q", name, raw)
	}
	return n, nil
}

func (w *Wasm) auditHandle(event, capName, path string, fields map[string]any) {
	if w.cfg.Audit == nil {
		return
	}
	if fields == nil {
		fields = make(map[string]any)
	}
	fields["plugin"] = w.pluginName
	fields["cap"] = capName
	if path != "" {
		fields["path"] = path
	}
	w.cfg.Audit(event, fields)
}

// openHandle 执行 fs.open：实际打开与路径/白名单校验由 host 的 OpenFile 回调完成。
func (w *Wasm) openHandle(ctx context.Context, args map[string]string) (any, error) {
	if w.cfg.OpenFile == nil {
		return nil, errors.New("runtime: wasm 句柄式文件能力未接入")
	}
	path, mode := args["path"], args["mode"]
	f, err := w.cfg.OpenFile(ctx, path, mode)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	if w.handlesClosing || w.stopped || w.failed {
		w.mu.Unlock()
		_ = f.Close()
		return nil, errors.New("runtime: wasm 实例已结束，fs.open 被拒")
	}
	w.nextHandle++
	id := w.nextHandle
	if w.handles == nil {
		w.handles = make(map[uint64]*fileHandle)
	}
	w.handles[id] = &fileHandle{
		id: id, path: path, openedBy: w.pluginName, mode: mode, owner: w, file: f,
	}
	w.mu.Unlock()
	return map[string]any{"handle": id}, nil
}

// lookupHandle 返回句柄对应的文件与逻辑路径；无效、已关闭、不属于本插件/本次实例一律拒绝。
func (w *Wasm) lookupHandle(id uint64, capName string) (*fileHandle, error) {
	w.mu.Lock()
	fh := w.handles[id]
	if fh != nil && (fh.owner != w || fh.openedBy != w.pluginName) {
		fh = nil
		w.mu.Unlock()
		err := fmt.Errorf("runtime: %s 句柄 %d 不属于当前插件或本次实例", capName, id)
		w.auditHandle("capability.denied", capName, "", map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	w.mu.Unlock()
	if fh == nil {
		err := fmt.Errorf("runtime: %s 句柄 %d 无效或已关闭", capName, id)
		w.auditHandle("capability.denied", capName, "", map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	return fh, nil
}

// readHandle 执行带 handle 的 fs.read；limit 校验在分配缓冲区前完成，不静默截断。
func (w *Wasm) readHandle(args map[string]string) (any, error) {
	id, err := parseHandleArg(args)
	if err != nil {
		w.auditHandle("capability.denied", "fs.read", "", map[string]any{"error": err.Error()})
		return nil, err
	}
	fh, err := w.lookupHandle(id, "fs.read")
	if err != nil {
		return nil, err
	}
	offset, err := parseReadIntArg(args, "offset")
	if err != nil || offset < 0 {
		if err == nil {
			err = fmt.Errorf("runtime: fs.read 的 offset 不能为负: %d", offset)
		}
		w.auditHandle("capability.denied", "fs.read", fh.path, map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	limit, err := parseReadIntArg(args, "limit")
	if err != nil {
		w.auditHandle("capability.denied", "fs.read", fh.path, map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	if limit <= 0 {
		err = fmt.Errorf("runtime: fs.read 的 limit 必须大于 0（收到 %d）", limit)
		w.auditHandle("capability.denied", "fs.read", fh.path, map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	if limit > int64(capability.MaxReadBytesPerCall) {
		err = fmt.Errorf("%w: 单次读取 %d 字节超过上限 %d",
			capability.ErrQuota, limit, capability.MaxReadBytesPerCall)
		w.auditHandle("capability.denied", "fs.read", fh.path, map[string]any{
			"handle": id, "offset": offset, "limit": limit, "error": err.Error(),
		})
		return nil, err
	}
	buf := make([]byte, int(limit))
	n, rerr := fh.file.ReadAt(buf, offset)
	if rerr != nil && !errors.Is(rerr, io.EOF) {
		err = fmt.Errorf("runtime: 读取句柄 %d 失败: %w", id, rerr)
		w.auditHandle("capability.denied", "fs.read", fh.path, map[string]any{
			"handle": id, "offset": offset, "limit": limit, "error": err.Error(),
		})
		return nil, err
	}
	eof := errors.Is(rerr, io.EOF)
	w.auditHandle("capability.call", "fs.read", fh.path, map[string]any{
		"handle": id, "offset": offset, "limit": limit, "bytes": n, "eof": eof,
	})
	return map[string]any{
		"data": base64.StdEncoding.EncodeToString(buf[:n]),
		"eof":  eof,
	}, nil
}

// closeHandle 执行 fs.close：先从表删除再关文件，失败也保持"已关闭"。
func (w *Wasm) closeHandle(args map[string]string) (any, error) {
	id, err := parseHandleArg(args)
	if err != nil {
		w.auditHandle("capability.denied", "fs.close", "", map[string]any{"error": err.Error()})
		return nil, err
	}
	w.mu.Lock()
	fh := w.handles[id]
	if fh != nil && (fh.owner != w || fh.openedBy != w.pluginName) {
		w.mu.Unlock()
		err := fmt.Errorf("runtime: fs.close 句柄 %d 不属于当前插件或本次实例", id)
		w.auditHandle("capability.denied", "fs.close", "", map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	if fh != nil {
		delete(w.handles, id)
	}
	w.mu.Unlock()
	if fh == nil {
		err := fmt.Errorf("runtime: fs.close 句柄 %d 无效或已关闭", id)
		w.auditHandle("capability.denied", "fs.close", "", map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	if err := fh.file.Close(); err != nil {
		err = fmt.Errorf("runtime: 关闭句柄 %d 失败: %w", id, err)
		w.auditHandle("capability.denied", "fs.close", fh.path, map[string]any{"handle": id, "error": err.Error()})
		return nil, err
	}
	w.auditHandle("capability.call", "fs.close", fh.path, map[string]any{"handle": id})
	return map[string]any{"ok": true}, nil
}

// closeAllHandles 关闭并清空当前实例的全部句柄，并禁止之后插入新句柄；可重入。
func (w *Wasm) closeAllHandles() int {
	w.mu.Lock()
	w.handlesClosing = true
	hs := w.handles
	w.handles = nil
	w.mu.Unlock()
	for _, fh := range hs {
		_ = fh.file.Close()
	}
	return len(hs)
}
