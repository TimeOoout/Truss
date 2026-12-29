// Package registry 管理已安装插件的记录与产物文件。
//
// 职责边界：
//   - 记录「装了什么」：UUID、名称、版本、目录、产物哈希、安装时间；
//   - 安装时**核对**产物哈希是否与清单声明一致，而不是替构建工具撒谎；
//   - 不负责启动插件（那是 scheduler），也不负责鉴权（那是能力网关）。
//
// 为什么 UUID 由这里分配：生成方（LLM）会重复、会编造 UUID。安装是唯一
// 能保证全局唯一的时刻——同一份清单被装两次，应该得到同一个 ID。
//
// 本文件（registry.go）：安装记录、UUID 分配、产物哈希核对与数据目录分配。
//
// truss: v2.7.4-alpha
package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/contract/gate"
	"github.com/TimeOoout/truss/internal/contract/manifest"
)

const (
	indexFile = "index.json"

	// pluginsDir 存放插件产物；dataDir 存放每个插件的数据。
	// 两者分开：升级换版本会换产物目录，但数据必须跟着插件走。
	pluginsDir = ".plugin"
	dataDir    = ".data"

	// unknownPublisher 用来兜住没写 publisher 的清单：
	// 否则数据目录会变成 .data//<name>，在 Windows 上等于根目录。
	unknownPublisher = "unknown"
)

// 注册表错误。上层据此区分「重复安装」「没装过」「产物被动过」。
var (
	ErrAlreadyInstalled = errors.New("registry: 同一版本已经安装")
	ErrNotFound         = errors.New("registry: 插件未安装")
	ErrHashMismatch     = errors.New("registry: 产物哈希与清单声明不一致")
	ErrInvalidEntry     = errors.New("registry: 产物路径不合法")
	ErrUnsupportedEnv   = errors.New("registry: 当前环境不满足插件声明")
	ErrNameConflict     = errors.New("registry: 同名插件已被其他发布者占用")
)

// RejectedError 表示安装被 Gate 拒绝，携带结构化诊断。
//
// 只用字符串会让调用方（尤其是按诊断自修的 LLM）拿不到规则 ID 与路径。
type RejectedError struct {
	Violations []manifest.Violation
}

func (e *RejectedError) Error() string {
	// 只取 error 级别的第一条：violations 里混着 warning，
	// 拿 warning 当拒绝原因会误导调用方。
	for _, v := range e.Violations {
		if v.Severity == manifest.SeverityError {
			return fmt.Sprintf("registry: 安装被拒绝: [%s] %s", v.RuleID, v.Message)
		}
	}
	return "registry: 安装被拒绝"
}

// Unwrap 让 errors.Is(err, ErrRejected) 成立。
func (e *RejectedError) Unwrap() error { return ErrRejected }

// ErrRejected 是安装被 Gate 拒绝的哨兵错误。
var ErrRejected = errors.New("registry: 安装被拒绝")

// Record 是一条安装记录。
type Record struct {
	// ID 是安装时分配的 UUIDv7，全局唯一且按时间有序。
	ID string `json:"id"`

	Name      string `json:"name"`
	Version   string `json:"version"`
	Publisher string `json:"publisher,omitempty"`

	// Dir 是插件目录名，相对 <root>/plugins。
	Dir string `json:"dir"`

	// Entry 是产物文件名，相对插件目录。
	Entry string `json:"entry"`

	// Hash 是安装时计算的产物 sha256。
	//
	// 存在这里的意义：下次启动/升级时可以校验文件有没有被替换过。
	// 它不是签名，防不住蓄意伪造，但能发现"装完之后被改过"。
	Hash string `json:"hash"`

	// FileHashes 是安装包内全部文件（entry/manifest/附加 .py）的 SHA-256，供启动/load 校验。
	FileHashes map[string]string `json:"fileHashes,omitempty"`

	InstalledAt time.Time `json:"installedAt"`

	// Manifest 是规范化的清单原文，供列表与启动时使用。
	Manifest json.RawMessage `json:"manifest"`
}

// Package 是一次安装请求：清单 + 产物字节。
type Package struct {
	Manifest *manifest.Manifest
	Entry    []byte
	// Files 是 mode=python 的附加脚本文件（flat 文件名，如 truss_sdk.py）；在插件目录中与入口同放。
	Files map[string][]byte
}

// index 是落盘的索引文件。
//
// Version 写的是**写入它的 truss 版本**（如 v1.0.9-rc），不是索引格式号。
// 之前这里是个整数（schema 版本）；v2 之前不做数据迁移，所以直接改成当前版本，
// 这样打开文件就知道"这个数据目录是哪个 truss 建的"。
type index struct {
	Version string   `json:"version"`
	Records []Record `json:"records"`
}

// Registry 是文件系统支持的注册表。
type Registry struct {
	root string

	// version 是当前 truss 版本，写索引时落盘（由 app 从 main.version 传下来）。
	version string

	// beforeRemove 在删除旧版本目录前调用（升级时用来停掉占用文件的进程）。
	beforeRemove func()

	mu      sync.Mutex
	records []Record

	// recovery 记录本次 Open 是否从 .plugin 重建了索引，供启动日志与测试读取。
	recovery Recovery
}

// OpenOption 配置 Open 的可选项。
type OpenOption func(*openOptions)

type openOptions struct {
	version string
}

// WithVersion 指定重建索引时写入的 truss 版本（启动时传当前版本，避免写成 dev）。
func WithVersion(v string) OpenOption {
	return func(o *openOptions) { o.version = strings.TrimSpace(v) }
}

// SetVersion 设置写入索引的 truss 版本（由 app 在启动时传入）。
func (r *Registry) SetVersion(v string) { r.version = v }

// UninstallPurge 卸载插件并删除它的数据目录（显式 purge）。
//
// 默认 Uninstall 保留数据：升级要复用、卸载不该顺手删用户数据。
// 需要"清干净"时必须显式调用这条，页面上的 checkbox 对应它。
func (r *Registry) UninstallPurge(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, rec := range r.records {
		if rec.ID != id {
			continue
		}
		if err := os.RemoveAll(filepath.Join(r.root, pluginsDir, rec.Dir)); err != nil {
			return fmt.Errorf("registry: 删除插件目录失败: %w", err)
		}
		if err := os.RemoveAll(r.DataDir(rec)); err != nil {
			return fmt.Errorf("registry: 删除数据目录失败: %w", err)
		}
		r.records = append(r.records[:i], r.records[i+1:]...)
		return r.saveLocked()
	}
	return fmt.Errorf("%w: %s", ErrNotFound, id)
}

// ManifestJSON 返回某个已安装插件的 manifest.json 原文。
func (r *Registry) ManifestJSON(id string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, rec := range r.records {
		if rec.ID != id {
			continue
		}
		path := filepath.Join(r.root, pluginsDir, rec.Dir, "manifest.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("registry: 读取清单失败: %w", err)
		}
		return raw, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
}

// SetBeforeRemove 注册"删除旧版本目录前"的钩子（升级时停进程用，CR-090）。
func (r *Registry) SetBeforeRemove(fn func()) { r.beforeRemove = fn }

// Open 打开（或创建）一个注册表。
//
// root 是数据根目录，插件产物放在 <root>/plugins/<dir>/，
// 索引放在 <root>/index.json。
//
// index.json 缺失或 records 为空时，会尝试从 <root>/.plugin 下的 manifest.json 重建记录并
// 原子写回（011）；损坏的索引不自动覆盖，仍返回错误。可用 WithVersion 指定写回的版本。
func Open(root string, opts ...OpenOption) (*Registry, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("registry: root 不能为空")
	}
	if err := os.MkdirAll(filepath.Join(root, pluginsDir), 0o755); err != nil {
		return nil, fmt.Errorf("registry: 创建目录失败: %w", err)
	}

	var cfg openOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	r := &Registry{root: root, version: cfg.version}

	raw, err := os.ReadFile(filepath.Join(root, indexFile))
	if errors.Is(err, os.ErrNotExist) {
		if rerr := r.recoverFromPlugins(); rerr != nil {
			return nil, rerr
		}
		return r, nil
	}
	if err != nil {
		return nil, fmt.Errorf("registry: 读取索引失败: %w", err)
	}

	// 用 RawMessage 读 version：旧文件里它是数字（schema 版本），新文件里是字符串。
	// 不迁移、也不报错——读到什么就是什么，下次写入时自然变成当前版本。
	var rawIdx struct {
		Version json.RawMessage `json:"version"`
		Records []Record        `json:"records"`
	}
	if err := json.Unmarshal(raw, &rawIdx); err != nil {
		return nil, fmt.Errorf("registry: 索引损坏: %w", err)
	}
	if len(rawIdx.Version) > 0 && rawIdx.Version[0] == '"' {
		var v string
		if json.Unmarshal(rawIdx.Version, &v) == nil && r.version == "" {
			r.version = v
		}
	}
	r.records = rawIdx.Records
	if len(r.records) == 0 {
		if rerr := r.recoverFromPlugins(); rerr != nil {
			return nil, rerr
		}
	}
	return r, nil
}

// List 返回全部安装记录，按发布者、名称、版本排序。
func (r *Registry) List() []Record {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := append([]Record(nil), r.records...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Publisher != out[j].Publisher {
			return out[i].Publisher < out[j].Publisher
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out
}

// Get 按 ID 查找记录。
func (r *Registry) Get(id string) (Record, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, rec := range r.records {
		if rec.ID == id {
			return rec, true
		}
	}
	return Record{}, false
}

// Install 安装一批插件。
//
// 整体语义：**要么全装，要么全不装**。先对「已安装 + 待安装」做一次完整校验，
// 有阻塞级违规就整体拒绝——不会出现"装进去一半才发现冲突"。
func (r *Registry) Install(pkgs []Package) ([]Record, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}

	// 1. 输入检查
	byKey := make(map[string]bool, len(pkgs))
	for _, p := range pkgs {
		if p.Manifest == nil {
			return nil, errors.New("registry: 安装包缺少清单")
		}
		key := manifest.NodeIDFor(p.Manifest)
		if byKey[key] {
			return nil, fmt.Errorf("registry: 同一批里出现重复清单 %s", key)
		}
		byKey[key] = true
	}

	// 2. 与已安装集合一起校验：依赖图的问题只有在集合上才看得见
	all := make([]*manifest.Manifest, 0, len(r.records)+len(pkgs))
	for _, rec := range r.List() {
		m, err := decodeManifest(rec)
		if err != nil {
			return nil, err
		}
		all = append(all, m)
	}
	for _, p := range pkgs {
		// 校验之前就归一：M-013 的校验与后续的目录、比较都要用同一个值（CR-088）。
		p.Manifest.Declared.Publisher = strings.ToLower(strings.TrimSpace(p.Manifest.Declared.Publisher))
		all = append(all, p.Manifest)
	}

	res, err := gate.CheckInstall(all)
	if err != nil {
		// 解析类错误也要走"被拒绝"这条路：否则 HTTP 只能回 500。
		// 若 Gate 已产出诊断，必须带上——只给一句文本等于丢失可自修的信息（CR-064 残余）。
		if len(res.Violations) > 0 {
			return nil, &RejectedError{Violations: res.Violations}
		}
		return nil, fmt.Errorf("%w: %v", ErrRejected, err)
	}
	if res.Blocking() {
		return nil, &RejectedError{Violations: res.Violations}
	}

	// 2.5 环境兼容性：跑不起来的插件不该被装进去。
	for _, p := range pkgs {
		if !p.Manifest.Declared.Supported(runtime.GOOS, runtime.GOARCH) {
			return nil, fmt.Errorf("%w: %s 声明仅支持 %v", ErrUnsupportedEnv, p.Manifest.Declared.Name, p.Manifest.Declared.Environments)
		}
	}

	// 3. 落盘 + 更新记录
	r.mu.Lock()
	defer r.mu.Unlock()

	added := make([]Record, 0, len(pkgs))
	pluginRoot := filepath.Join(r.root, pluginsDir)
	backupDir, berr := os.MkdirTemp(r.root, ".install-backup-*")
	if berr != nil {
		return nil, fmt.Errorf("registry: 创建安装备份失败: %w", berr)
	}
	defer os.RemoveAll(backupDir)
	oldRecords := append([]Record(nil), r.records...)
	if _, statErr := os.Stat(pluginRoot); statErr == nil {
		if cerr := copyTree(pluginRoot, filepath.Join(backupDir, "plugins")); cerr != nil {
			return nil, fmt.Errorf("registry: 备份旧插件目录失败: %w", cerr)
		}
	}
	rollback := func() {
		_ = os.RemoveAll(pluginRoot)
		if _, statErr := os.Stat(filepath.Join(backupDir, "plugins")); statErr == nil {
			_ = copyTree(filepath.Join(backupDir, "plugins"), pluginRoot)
		}
		r.records = oldRecords
	}
	for _, p := range pkgs {
		rec, err := r.installOne(p)
		if err != nil {
			rollback()
			return nil, err
		}
		added = append(added, rec)
	}
	if err := r.saveLocked(); err != nil {
		rollback()
		return nil, err
	}
	return added, nil
}

// installOne 写一个插件的产物与记录。调用方必须持有锁。
func (r *Registry) installOne(p Package) (Record, error) {
	// publisher 大小写不敏感：在清单本身上归一，记录与目录才会一致（CR-088）。
	p.Manifest.Declared.Publisher = strings.ToLower(strings.TrimSpace(p.Manifest.Declared.Publisher))
	d := p.Manifest.Declared

	hash := sha256.Sum256(p.Entry)
	sum := hex.EncodeToString(hash[:])

	// 清单声明了产物哈希就必须对得上。对不上说明「清单和文件不是一对」，
	// 这是安装期最值得拦的一类错误：装进去的东西和描述的不一样。
	if declared := p.Manifest.Observed; declared != nil && declared.Artifact.SHA256 != "" {
		if !strings.EqualFold(declared.Artifact.SHA256, sum) {
			return Record{}, fmt.Errorf("%w: 清单声明 %s，实际 %s",
				ErrHashMismatch, declared.Artifact.SHA256, sum)
		}
	}

	entry, err := entryPath(p.Manifest)
	if err != nil {
		return Record{}, err
	}

	// Different publishers are different plugin identities. Keep their
	// artifact trees separate; publisher-less test/legacy manifests keep
	// the original flat layout.
	dir := pluginDirName(d.Publisher, d.Name, d.Version)

	// Same publisher+name is the upgrade lane. Other publishers with the same
	// short name are different identities and may coexist.
	existingID := ""
	for _, rec := range r.records {
		if rec.Publisher == d.Publisher && rec.Name == d.Name {
			if rec.Version == d.Version {
				return Record{}, fmt.Errorf("%w: %s@%s", ErrAlreadyInstalled, d.Name, d.Version)
			}
			existingID = rec.ID // 升级：沿用 ID，保证引用稳定
		}
	}

	raw, err := json.Marshal(p.Manifest)
	if err != nil {
		return Record{}, fmt.Errorf("registry: 序列化清单失败: %w", err)
	}

	pluginDir := filepath.Join(r.root, pluginsDir, dir)
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		return Record{}, fmt.Errorf("registry: 创建插件目录失败: %w", err)
	}
	installedOK := false
	defer func() {
		if !installedOK {
			_ = os.RemoveAll(pluginDir)
		} // CR-172：写入中途失败不留下半装目录
	}()
	// 数据目录按 publisher/name 分组：与版本无关，升级不会丢数据（ROADMAP M6）。
	if err := os.MkdirAll(r.DataDirFor(d.Publisher, d.Name), 0o755); err != nil {
		return Record{}, fmt.Errorf("registry: 创建数据目录失败: %w", err)
	}
	// exec 产物必须可执行：Linux/macOS 上 0644 会让插件永远起不来（CR-072）。
	entryMode := os.FileMode(0o644)
	if d.Mode == manifest.ModeExec {
		entryMode = 0o755
	}
	if err := os.WriteFile(filepath.Join(pluginDir, entry), p.Entry, entryMode); err != nil {
		return Record{}, fmt.Errorf("registry: 写入产物失败: %w", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"), raw, 0o644); err != nil {
		return Record{}, fmt.Errorf("registry: 写入清单失败: %w", err)
	}
	for name, data := range p.Files {
		if name == "" || name == "manifest.json" || name == entry || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") {
			return Record{}, fmt.Errorf("%w: 非法附加文件 %q", ErrBadPackage, name)
		}
		if strings.Contains(name, "/") && (d.UI == nil || !d.UI.AllowsFile(name)) {
			return Record{}, fmt.Errorf("%w: 非法附加文件 %q", ErrBadPackage, name)
		}
		dest := filepath.Join(pluginDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return Record{}, fmt.Errorf("registry: 创建静态目录失败: %w", err)
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return Record{}, fmt.Errorf("registry: 写入附加文件 %s 失败: %w", name, err)
		}
	}

	id := existingID
	if id == "" {
		id, err = newUUIDv7(time.Now())
		if err != nil {
			return Record{}, err
		}
	}

	// 升级时把旧版本目录与记录清掉。
	if existingID != "" {
		for i, rec := range r.records {
			if rec.ID == existingID {
				if r.beforeRemove != nil {
					r.beforeRemove()
				}
				if err := os.RemoveAll(filepath.Join(r.root, pluginsDir, rec.Dir)); err != nil {
					return Record{}, fmt.Errorf("registry: 清理旧版本目录失败: %w", err)
				}
				r.records = append(r.records[:i], r.records[i+1:]...)
				break
			}
		}
	}

	fileHashes := map[string]string{entry: sum, "manifest.json": hashHex(raw)}
	for name, data := range p.Files {
		fileHashes[name] = hashHex(data)
	}
	rec := Record{
		ID:          id,
		FileHashes:  fileHashes,
		Name:        d.Name,
		Version:     d.Version,
		Publisher:   d.Publisher,
		Dir:         dir,
		Entry:       entry,
		Hash:        sum,
		InstalledAt: time.Now().UTC(),
		Manifest:    raw,
	}
	r.records = append(r.records, rec)
	installedOK = true
	return rec, nil
}

// Uninstall 卸载一个插件：删记录、删目录。
func (r *Registry) Uninstall(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, rec := range r.records {
		if rec.ID != id {
			continue
		}
		if err := os.RemoveAll(filepath.Join(r.root, pluginsDir, rec.Dir)); err != nil {
			return fmt.Errorf("registry: 删除插件目录失败: %w", err)
		}
		r.records = append(r.records[:i], r.records[i+1:]...)
		return r.saveLocked()
	}
	return fmt.Errorf("%w: %s", ErrNotFound, id)
}

// saveLocked 原子写索引：先写临时文件再 rename。
//
// 直接覆盖写有风险：写到一半崩溃会留下半个 JSON，下次启动就读不出注册表了。
// 调用方必须持有锁。
func (r *Registry) saveLocked() error {
	ver := r.version
	if ver == "" {
		ver = "dev"
	}
	idx := index{Version: ver, Records: r.records}
	raw, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return fmt.Errorf("registry: 序列化索引失败: %w", err)
	}

	final := filepath.Join(r.root, indexFile)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("registry: 写索引失败: %w", err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf("registry: 替换索引失败: %w", err)
	}
	return nil
}

// entryPath 决定产物文件在插件目录里的文件名。
//
// 只允许单层文件名：路径穿越（"../x"）和子目录都要拒绝，
// 否则清单里的一个字段就能把文件写到插件目录外面。
func entryPath(m *manifest.Manifest) (string, error) {
	var p string
	if m.Declared.Mode == manifest.ModeWasm {
		p = m.Declared.Runtime.Entry
	} else {
		p = filepath.Base(m.Declared.Runtime.Command)
	}

	p = strings.TrimSpace(p)
	if p == "" || p == "." || p == ".." {
		return "", fmt.Errorf("%w: %q", ErrInvalidEntry, p)
	}
	if strings.ContainsAny(p, `/\`) {
		return "", fmt.Errorf("%w: 不允许子目录或路径穿越 %q", ErrInvalidEntry, p)
	}
	return p, nil
}

// pluginDirName 返回插件产物相对 <root>/.plugin 的目录名（slash 形式）。
func pluginDirName(publisher, name, version string) string {
	dir := fmt.Sprintf("%s-%s", name, version)
	if publisher != "" {
		dir = publisher + "/" + dir
	}
	return dir
}

// Root 返回数据根目录。
func (r *Registry) Root() string { return r.root }

// DataDirFor 返回某个插件的数据目录：<root>/.data/<publisher>/<name>。
//
// 按 publisher/name 而不是 name-version：升级换版本时数据必须保留。
// publisher 为空时归一到 unknown，避免拼出空路径段。
func (r *Registry) DataDirFor(publisher, name string) string {
	if strings.TrimSpace(publisher) == "" {
		publisher = unknownPublisher
	}
	dir := filepath.Join(r.root, dataDir, publisher, name)

	// 防御：即使校验漏了（或旧记录里存了坏 publisher），也不允许把数据目录带出 root。
	base := filepath.Join(r.root, dataDir) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(dir)+string(os.PathSeparator), base) {
		dir = filepath.Join(r.root, dataDir, unknownPublisher, name)
	}
	return dir
}

// DataDir 返回一条安装记录对应的数据目录。
func (r *Registry) DataDir(rec Record) string {
	return r.DataDirFor(rec.Publisher, rec.Name)
}

// decodeManifest 把记录里的清单原文还原成对象。
func decodeManifest(rec Record) (*manifest.Manifest, error) {
	var m manifest.Manifest
	if err := json.Unmarshal(rec.Manifest, &m); err != nil {
		return nil, fmt.Errorf("registry: 记录 %s 的清单损坏: %w", rec.ID, err)
	}
	return &m, nil
}

// ListReadOnly 只读读取 <root>/index.json 的安装记录；不创建目录、不写任何文件（MCP status 用，CR-104）。
func ListReadOnly(root string) ([]Record, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("registry: root 不能为空")
	}
	raw, err := os.ReadFile(filepath.Join(root, indexFile))
	if errors.Is(err, os.ErrNotExist) {
		return []Record{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("registry: 读取索引失败: %w", err)
	}
	var idx struct {
		Records []Record `json:"records"`
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		return nil, fmt.Errorf("registry: 索引损坏: %w", err)
	}
	out := append([]Record(nil), idx.Records...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	if out == nil {
		return []Record{}, nil
	}
	return out, nil
}

func hashHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func copyTree(src, dst string) error {
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, e := range ents {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyTree(sp, dp); err != nil {
				return err
			}
			continue
		}
		raw, err := os.ReadFile(sp)
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if err := os.WriteFile(dp, raw, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}
