/**
 * Truss DSH session router — mounts one Truss MCP client per Agent, selected by
 * the Agent session's cwd. Explicit truss.project/hook.json (or workspace
 * .truss/hook.json) wins; otherwise the user-level instance registry is matched
 * against each instance's dynamically read project roots.
 *
 * Routing behavior contract: truss.dsh-route/v1 shared fixture at
 * internal/services/dshroute/testdata/dsh-route/cases.json. Changing route
 * resolution rules must update Go, this JS router and the fixture together.
 *
 * truss: v2.7.7-alpha
 */

import { readFileSync, readdirSync, statSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import * as trussMcpClient from '@deepseek-ai/dsh-mcp-client'

export const name = 'truss-dsh-session-router'
export const inject = ['agents']

const HOOK_SCHEMA = 'truss.hook-project/v1'
const INSTANCE_SCHEMA = 'truss.instance/v1'
const SERVER_NAME_PATTERN = /^[A-Za-z0-9_-]{1,32}$/
const TOP_KEYS = new Set(['schema', 'trussExe', 'projectDir', 'dataDir', 'mcp'])
const MCP_KEYS = new Set(['enabled', 'allowWrite'])

function isDir(path) {
  try {
    return statSync(path).isDirectory()
  } catch {
    return false
  }
}

function isFile(path) {
  try {
    return statSync(path).isFile()
  } catch {
    return false
  }
}

function normalizedCwd(cwd) {
  let dir = resolve(typeof cwd === 'string' && cwd.trim() !== '' ? cwd.trim() : process.cwd())
  try {
    if (!statSync(dir).isDirectory()) dir = dirname(dir)
  } catch {
    // A vanished cwd can still be matched by its path; registry lookups will
    // simply find no existing project roots.
  }
  return dir
}

export function pathWithin(base, target) {
  const rel = relative(base, target)
  return rel === '' || (rel !== '..' && !rel.startsWith('..' + sep) && !isAbsolute(rel))
}

function assertKnownKeys(obj, allowed, label) {
  for (const key of Object.keys(obj)) {
    if (!allowed.has(key)) throw new Error(`${label} 含未知字段 ${key}`)
  }
}

function parseObject(raw, label) {
  let value
  try {
    value = JSON.parse(raw)
  } catch (error) {
    throw new Error(`${label} 不是合法 JSON: ${error instanceof Error ? error.message : String(error)}`)
  }
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    throw new Error(`${label} 必须是 JSON 对象`)
  }
  return value
}

function readProjectRoute(configPath, baseDir, defaultProjectDir) {
  const raw = readFileSync(configPath, 'utf8')
  const cfg = parseObject(raw, configPath)
  assertKnownKeys(cfg, TOP_KEYS, configPath)
  if (cfg.schema !== HOOK_SCHEMA) {
    throw new Error(`${configPath} 的 schema=${JSON.stringify(cfg.schema)}，必须为 ${HOOK_SCHEMA}`)
  }
  if (typeof cfg.dataDir !== 'string' || cfg.dataDir.trim() === '') {
    throw new Error(`${configPath} 缺少 dataDir`)
  }
  for (const key of ['trussExe', 'projectDir']) {
    if (cfg[key] !== undefined && typeof cfg[key] !== 'string') {
      throw new Error(`${configPath} 的 ${key} 必须是字符串`)
    }
  }
  let mcpEnabled = true
  let mcpAllowWrite = true
  if (cfg.mcp !== undefined) {
    if (cfg.mcp === null || typeof cfg.mcp !== 'object' || Array.isArray(cfg.mcp)) {
      throw new Error(`${configPath} 的 mcp 必须是对象`)
    }
    assertKnownKeys(cfg.mcp, MCP_KEYS, `${configPath} 的 mcp`)
    for (const key of ['enabled', 'allowWrite']) {
      if (cfg.mcp[key] !== undefined && typeof cfg.mcp[key] !== 'boolean') {
        throw new Error(`${configPath} 的 mcp.${key} 必须是布尔值`)
      }
    }
    if (cfg.mcp.enabled !== undefined) mcpEnabled = cfg.mcp.enabled
    if (cfg.mcp.allowWrite !== undefined) mcpAllowWrite = cfg.mcp.allowWrite
  }
  const trussExe = typeof cfg.trussExe === 'string' && cfg.trussExe.trim() !== ''
    ? resolve(baseDir, cfg.trussExe.trim())
    : ''
  if (trussExe !== '' && !isFile(trussExe)) {
    throw new Error(`${configPath} 的 trussExe 不可用: ${trussExe}`)
  }
  let projectDir = ''
  if (typeof cfg.projectDir === 'string' && cfg.projectDir.trim() !== '') {
    projectDir = resolve(baseDir, cfg.projectDir.trim())
  } else if (typeof defaultProjectDir === 'string' && defaultProjectDir.trim() !== '') {
    projectDir = resolve(defaultProjectDir)
  }
  if (projectDir === '') {
    throw new Error(`${configPath} 缺少 projectDir（.truss 配置必须显式指向含 truss.project 的项目）`)
  }
  if (!isDir(join(projectDir, 'truss.project'))) {
    throw new Error(`${configPath} 的 projectDir=${projectDir} 下找不到 truss.project`)
  }
  return {
    source: 'project-config',
    configPath,
    baseDir,
    projectDir,
    trussExe,
    dataDir: resolve(baseDir, cfg.dataDir.trim()),
    mcpEnabled,
    mcpAllowWrite,
  }
}

/** Find an explicit project/workspace route from cwd upward; null when absent. */
export function discoverProjectConfig(cwd) {
  let dir = normalizedCwd(cwd)
  for (;;) {
    const candidates = [
      { path: join(dir, 'truss.project', 'hook.json'), defaultProjectDir: dir },
      {
        path: join(dir, '.truss', 'hook.json'),
        defaultProjectDir: isDir(join(dir, 'truss.project')) ? dir : '',
      },
    ]
    for (const candidate of candidates) {
      if (!isFile(candidate.path)) continue
      return readProjectRoute(candidate.path, dir, candidate.defaultProjectDir)
    }
    const parent = dirname(dir)
    if (parent === dir) return null
    dir = parent
  }
}

/** Fixed user-level registry directory; TRUSS_INSTANCE_DIR overrides for tests/custom installs. */
export function registryDir(options = {}) {
  const configured = options.registryDir !== undefined && options.registryDir !== null
    ? options.registryDir
    : process.env.TRUSS_INSTANCE_DIR
  if (typeof configured === 'string' && configured.trim() !== '') return resolve(configured.trim())
  return join(homedir(), '.truss', 'instances')
}

function readRegistryEntries(options = {}) {
  const dir = registryDir(options)
  let names
  try {
    names = readdirSync(dir)
  } catch {
    return []
  }
  const entries = []
  for (const name of names) {
    if (!name.toLowerCase().endsWith('.json')) continue
    let entry
    try {
      entry = parseObject(readFileSync(join(dir, name), 'utf8'), join(dir, name))
    } catch {
      continue
    }
    if (entry.schema !== INSTANCE_SCHEMA) continue
    if (typeof entry.id !== 'string' || entry.id.trim() === '') continue
    if (typeof entry.exe !== 'string' || !isAbsolute(entry.exe)) continue
    if (typeof entry.dataDir !== 'string' || !isAbsolute(entry.dataDir)) continue
    if (entry.workspace !== undefined && entry.workspace !== '') {
      if (typeof entry.workspace !== 'string' || !isAbsolute(entry.workspace)) continue
    } else {
      entry.workspace = ''
    }
    entries.push(entry)
  }
  entries.sort((a, b) => {
    const ta = Date.parse(a.updatedAt ?? '') || 0
    const tb = Date.parse(b.updatedAt ?? '') || 0
    return tb - ta || String(a.id).localeCompare(String(b.id))
  })
  return entries
}

function instanceProjects(entry) {
  const projectsDir = join(entry.dataDir, 'projects')
  let names
  try {
    names = readdirSync(projectsDir)
  } catch {
    return []
  }
  const seen = new Set()
  const roots = []
  for (const name of names) {
    if (name.startsWith('_') || name.startsWith('.')) continue
    let root
    try {
      root = readFileSync(join(projectsDir, name, 'root.txt'), 'utf8').trim()
    } catch {
      continue
    }
    if (root === '') continue
    root = resolve(root)
    if (!isDir(join(root, 'truss.project'))) continue
    const key = process.platform === 'win32' ? root.toLowerCase() : root
    if (seen.has(key)) continue
    seen.add(key)
    roots.push(root)
  }
  roots.sort()
  return roots
}

function preferNewest(candidates) {
  let best = candidates[0]
  let bestAt = Date.parse(best.entry.updatedAt ?? '') || 0
  for (const candidate of candidates.slice(1)) {
    const at = Date.parse(candidate.entry.updatedAt ?? '') || 0
    if (at > bestAt) {
      best = candidate
      bestAt = at
    }
  }
  return best
}

function routeFromCandidate(candidate) {
  if (!isFile(candidate.entry.exe)) {
    throw new Error(`实例 ${candidate.entry.id} 注册的 exe 不可用: ${candidate.entry.exe}`)
  }
  if (!isDir(candidate.entry.dataDir)) {
    throw new Error(`实例 ${candidate.entry.id} 注册的 dataDir 不可用: ${candidate.entry.dataDir}`)
  }
  return {
    source: 'instance-registry',
    instanceId: candidate.entry.id,
    projectDir: candidate.root,
    trussExe: candidate.entry.exe,
    dataDir: candidate.entry.dataDir,
  }
}

/** Match a cwd against the fixed instance registry. */
export function resolveRegistryRoute(cwd, options = {}) {
  return resolveRegistryRouteFromEntries(cwd, readRegistryEntries(options), options)
}

function resolveRegistryRouteFromEntries(cwd, entries, options = {}) {
  const abs = normalizedCwd(cwd)
  entries = (entries || []).filter((entry) => typeof entry.addr === 'string' && entry.addr.trim() !== '')
  if (entries.length === 0) return null
  const candidates = []
  for (const entry of entries) {
    for (const root of instanceProjects(entry)) candidates.push({ entry, root })
  }
  if (candidates.length === 0) return null
  const exact = candidates.filter((candidate) => pathWithin(candidate.root, abs))
  if (exact.length > 0) {
    let maxLength = 0
    for (const candidate of exact) maxLength = Math.max(maxLength, candidate.root.length)
    const deepest = exact.filter((candidate) => candidate.root.length === maxLength)
    const roots = new Set(deepest.map((candidate) => process.platform === 'win32' ? candidate.root.toLowerCase() : candidate.root))
    if (roots.size > 1) {
      throw new Error(`cwd ${abs} 同时位于多个已注册 Truss 项目中：${[...new Set(deepest.map((c) => c.root))].join(', ')}；请用 hook.json 的 projectDir 明确指定`)
    }
    return routeFromCandidate(preferNewest(deepest))
  }
  const workspaceCandidates = []
  const workspaceRoots = new Set()
  for (const candidate of candidates) {
    const workspace = candidate.entry.workspace
    if (typeof workspace !== 'string' || workspace === '') continue
    if (!pathWithin(workspace, abs)) continue
    if (!pathWithin(workspace, candidate.root)) continue
    workspaceCandidates.push(candidate)
    workspaceRoots.add(process.platform === 'win32' ? candidate.root.toLowerCase() : candidate.root)
  }
  if (workspaceRoots.size === 0) return null
  if (workspaceRoots.size > 1) {
    throw new Error(`cwd ${abs} 所属的已注册 workspace 下有多个 Truss 项目：${[...new Set(workspaceCandidates.map((c) => c.root))].join(', ')}；请用 hook.json 的 projectDir 或把 cwd 切到项目内`)
  }
  return routeFromCandidate(preferNewest(workspaceCandidates))
}

function normalizeOptions(rawConfig = {}) {
  const config = rawConfig && typeof rawConfig === 'object' ? rawConfig : {}
  const serverName = typeof config.serverName === 'string' && config.serverName !== '' ? config.serverName : 'truss'
  if (!SERVER_NAME_PATTERN.test(serverName)) {
    throw new Error(`truss-dsh-session-router: serverName ${JSON.stringify(serverName)} 必须匹配 ${SERVER_NAME_PATTERN}`)
  }
  const toolLoading = config.toolLoading === undefined ? 'on-demand' : config.toolLoading
  if (toolLoading !== 'eager' && toolLoading !== 'on-demand') {
    throw new Error('truss-dsh-session-router: toolLoading 只能是 eager 或 on-demand')
  }
  return {
    defaultTrussExe: typeof config.defaultTrussExe === 'string' && config.defaultTrussExe.trim() !== ''
      ? resolve(config.defaultTrussExe.trim())
      : '',
    registryDir: typeof config.registryDir === 'string' && config.registryDir.trim() !== ''
      ? resolve(config.registryDir.trim())
      : undefined,
    serverName,
    toolLoading,
    allowWriteByDefault: config.allowWriteByDefault !== false,
    healthCheck: typeof config.healthCheck === 'function' ? config.healthCheck : undefined,
  }
}

function routeFromExplicit(explicit, options) {
  if (!explicit.mcpEnabled) {
    return { skip: true, reason: `mcp.enabled=false (${explicit.configPath})` }
  }
  const exe = explicit.trussExe || options.defaultTrussExe
  if (exe === '') {
    throw new Error(`${explicit.configPath} 未配置 trussExe，且 router 没有 defaultTrussExe`)
  }
  return {
    ...explicit,
    trussExe: exe,
    allowWrite: explicit.mcpAllowWrite,
  }
}

function routeFromRegistry(registry, options) {
  if (registry === null) {
    return { skip: true, reason: 'no explicit route or registered Truss project matches this session cwd' }
  }
  return {
    ...registry,
    allowWrite: options.allowWriteByDefault,
  }
}

function entryStale(entry, health) {
  if (typeof entry.addr !== 'string' || entry.addr.trim() === '') return true
  if (!health || health.alive !== true) return true
  if (health.pid > 0 && entry.pid > 0 && health.pid !== entry.pid) return true
  if (typeof health.version === 'string' && health.version !== ''
    && typeof entry.version === 'string' && entry.version !== ''
    && health.version !== entry.version) return true
  return false
}

async function fetchEntryHealth(entry) {
  if (typeof entry.addr !== 'string' || entry.addr.trim() === '') return null
  if (typeof fetch !== 'function') return { alive: false }
  const signal = typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function'
    ? AbortSignal.timeout(800)
    : undefined
  try {
    const response = await fetch(`http://${entry.addr.trim()}/healthz`, { signal })
    if (!response.ok) return { alive: false }
    const payload = await response.json()
    return {
      alive: true,
      pid: Number(payload?.pid) || 0,
      version: typeof payload?.version === 'string' ? payload.version.trim() : '',
    }
  } catch {
    return { alive: false }
  }
}

/**
 * Resolve the MCP route for one session cwd. Explicit hook.json wins;
 * the instance registry is consulted only when no explicit config exists.
 * This synchronous helper does not preflight registry /healthz; the router's
 * actual mount path uses resolveSessionRouteAsync, which filters stale entries.
 */
export function resolveSessionRoute(cwd, rawOptions = {}) {
  const options = normalizeOptions(rawOptions)
  const explicit = discoverProjectConfig(cwd)
  if (explicit !== null) {
    return routeFromExplicit(explicit, options)
  }
  return routeFromRegistry(resolveRegistryRoute(cwd, options), options)
}

/**
 * Resolve the route used by the real mount path, filtering registry entries
 * whose live /healthz contradicts the record (stale pid/version or no reply).
 * Entries without addr cannot be verified and are not eligible for routing.
 */
export async function resolveSessionRouteAsync(cwd, rawOptions = {}) {
  const options = normalizeOptions(rawOptions)
  const explicit = discoverProjectConfig(cwd)
  if (explicit !== null) return routeFromExplicit(explicit, options)
  const entries = readRegistryEntries(options)
  const healthy = []
  for (const entry of entries) {
    if (typeof entry.addr !== 'string' || entry.addr.trim() === '') continue
    let health
    try {
      health = typeof options.healthCheck === 'function' ? await options.healthCheck(entry) : await fetchEntryHealth(entry)
    } catch {
      health = { alive: false }
    }
    if (!entryStale(entry, health)) healthy.push(entry)
  }
  return routeFromRegistry(resolveRegistryRouteFromEntries(cwd, healthy, options), options)
}

/** Build the stdio MCP client config for one resolved route. */
export function buildMcpConfig(route, rawOptions = {}) {
  const options = normalizeOptions(rawOptions)
  if (route === null || typeof route !== 'object') throw new Error('truss session router: 缺少路由')
  if (typeof route.trussExe !== 'string' || route.trussExe.trim() === '') throw new Error('truss session router: 路由缺少 trussExe')
  if (typeof route.dataDir !== 'string' || route.dataDir.trim() === '') throw new Error('truss session router: 路由缺少 dataDir')
  if (typeof route.projectDir !== 'string' || !isDir(route.projectDir)) throw new Error(`truss session router: projectDir 不存在: ${route.projectDir}`)
  if (!isFile(route.trussExe)) throw new Error(`truss session router: trussExe 不存在: ${route.trussExe}`)
  const args = ['mcp', '-data', route.dataDir]
  if (route.allowWrite !== false) args.push('-allow-write')
  return {
    transport: 'stdio',
    serverName: options.serverName,
    command: route.trussExe,
    args,
    env: {},
    cwd: route.projectDir,
    toolCallTimeoutMs: 60000,
    startupTimeoutMs: 15000,
    closeTimeoutMs: 5000,
    expandTemplates: false,
    failOnStartupError: false,
    maxInstructionBytes: 32768,
    reconnect: { enabled: true, initialDelayMs: 500, maxDelayMs: 30000, maxAttempts: 10 },
    toolLoading: options.toolLoading,
    catalogDescriptionMaxLength: 160,
  }
}

export function sessionCwd(ctx, agent) {
  try {
    const current = ctx.get?.('workingDirectory')?.get?.(agent.session)
    if (typeof current === 'string' && current.trim() !== '') return current
  } catch {
    // fall through to the session header
  }
  const headerCwd = agent?.session?.header?.cwd
  if (typeof headerCwd === 'string' && headerCwd.trim() !== '') return headerCwd
  return process.cwd()
}

function defaultMcpPlugin() {
  if (typeof trussMcpClient.apply !== 'function') {
    throw new Error('@deepseek-ai/dsh-mcp-client 未导出 apply，无法挂载 Truss MCP')
  }
  return {
    name: trussMcpClient.name ?? 'mcp-client',
    inject: trussMcpClient.inject,
    Config: trussMcpClient.Config,
    apply: trussMcpClient.apply,
  }
}

/**
 * Apply the router. `mcpPlugin` is injectable for Node-level tests; Cordis calls
 * apply(ctx, config) with the default real mcp-client plugin.
 */
export async function applyWith(ctx, rawConfig = {}, mcpPlugin = null) {
  const options = normalizeOptions(rawConfig)
  const logger = ctx?.logger
  const info = (message) => {
    try { logger?.info?.(message) } catch { /* logging is best-effort */ }
  }
  const warn = (message) => {
    try { logger?.warn?.(message) } catch { /* logging is best-effort */ }
  }
  const mounts = new Map()
  let disposed = false
  let client = mcpPlugin

  async function mountAgent(agent) {
    if (!agent || mounts.has(agent) || disposed) return
    const record = { status: 'pending', fiber: undefined, route: undefined }
    mounts.set(agent, record)
    try {
      const cwd = sessionCwd(ctx, agent)
      const route = await resolveSessionRouteAsync(cwd, options)
      if (route.skip) {
        record.status = 'skipped'
        record.reason = route.reason
        info(`truss-dsh-session-router: skip session ${agent?.session?.id ?? 'unknown'} cwd=${cwd}: ${route.reason}`)
        return
      }
      const mcpConfig = buildMcpConfig(route, options)
      if (client === null) client = defaultMcpPlugin()
      const fiber = agent.ctx.plugin(client, mcpConfig)
      record.fiber = fiber
      record.route = route
      await fiber.await()
      if (disposed || !mounts.has(agent)) {
        try { await fiber.dispose?.() } catch { /* agent scope may already be unwound */ }
        return
      }
      record.status = 'mounted'
      info(`truss-dsh-session-router: mounted ${options.serverName} for ${agent.session?.id ?? 'unknown'} project=${route.projectDir} dataDir=${route.dataDir} source=${route.source}`)
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error)
      record.status = 'failed'
      record.error = message
      warn(`truss-dsh-session-router: mount failed for ${agent?.session?.id ?? 'unknown'}: ${message}`)
      if (record.fiber !== undefined) {
        try { await record.fiber.dispose?.() } catch { /* best-effort */ }
        record.fiber = undefined
      }
    }
  }

  ctx.effect(() => async () => {
    disposed = true
    const records = [...mounts.values()]
    mounts.clear()
    await Promise.allSettled(records.map((record) => Promise.resolve(record.fiber?.dispose?.())))
  }, 'truss-dsh-session-router: mounts')

  ctx.on('agent/created', async ({ agent }) => {
    await mountAgent(agent)
  })
  ctx.on('agent/disposed', ({ agent }) => {
    mounts.delete(agent)
  })

  const agents = ctx.get?.('agents')
  const live = typeof agents?.list === 'function' ? agents.list() : []
  await Promise.allSettled([...live].map((agent) => mountAgent(agent)))
  return { mounts, mountAgent, options }
}

export function apply(ctx, rawConfig = {}) {
  return applyWith(ctx, rawConfig, null)
}

export const __test = {
  instanceProjects,
  readRegistryEntries,
  normalizeOptions,
  defaultMcpPlugin,
}
