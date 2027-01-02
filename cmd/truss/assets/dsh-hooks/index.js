/**
 * Truss native DeepSeek Harness hook plugin.
 *
 * Replaces the external Claude Code hook bridge: it listens directly on DSH
 * extension points (agent/created, tools/pre-execute, tools/post-execute,
 * agent/turn-stopping, subagent/start), forwards a Truss-native JSON event to
 * the routed `truss hook --host generic`, and maps the generic allow/block +
 * context/message result back onto DSH decisions.
 *
 * Because it runs inside DSH it can read agent.session.header.parentSession
 * and origin, so descendant subagent sessions can inherit the parent's active
 * write round without a side-channel lineage file.
 *
 * Routing behavior contract: shared with internal/services/dshroute fixture
 * (truss.dsh-route/v1); only event/decision mapping lives here.
 *
 * truss: v2.7.10-alpha
 */

import { spawn } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { existsSync } from 'node:fs'
import { resolve } from 'node:path'

export const name = 'truss-dsh-hooks'
export const inject = []

const GUARDED_TOOL = /write|edit|patch|notebook|multiedit/i
const DEFAULT_TIMEOUT_MS = 900000
const MAX_OUTPUT_BYTES = 1 << 20
const MAX_ANCESTOR_DEPTH = 16

function asString(value) {
  return typeof value === 'string' ? value.trim() : ''
}

export function normalizeConfig(raw = {}) {
  const timeout = Number(raw && raw.defaultTimeoutMs)
  return {
    trussExe: asString(raw && raw.trussExe),
    dataDir: asString(raw && raw.dataDir),
    instanceDir: asString(raw && raw.instanceDir),
    defaultTimeoutMs: Number.isFinite(timeout) && timeout > 0 ? Math.floor(timeout) : DEFAULT_TIMEOUT_MS,
  }
}

function agentHeader(agent) {
  const header = agent && agent.session && agent.session.header
  return header && typeof header === 'object' ? header : {}
}

function agentCwd(ctx, agent) {
  try {
    const workingDirectory = ctx.get?.('workingDirectory')
    const current = workingDirectory?.get?.(agent?.session)
    if (typeof current === 'string' && current.trim() !== '') return current
  } catch {
    // fall through to the session header
  }
  const cwd = agentHeader(agent).cwd
  return typeof cwd === 'string' && cwd.trim() !== '' ? cwd : process.cwd()
}

/**
 * In-memory child -> parent session map. DSH's SessionHeader carries the direct
 * parentSession; the map lets us walk nested subagent chains. Only subagent
 * sessions (origin === "subagent") expose ancestors to Truss; side/rewind
 * sessions stay fail-closed even if they have a parentSession.
 */
export function createLineage() {
  const parents = new Map()

  function rememberHeader(header) {
    const id = asString(header && header.id)
    const parent = asString(header && header.parentSession)
    if (id && parent && id !== parent) parents.set(id, parent)
  }

  return {
    remember(agent) {
      rememberHeader(agentHeader(agent))
    },
    rememberRun(info) {
      const id = asString(info && info.id)
      const parent = asString(info && info.parentSessionId)
      if (id && parent && id !== parent) parents.set(id, parent)
    },
    payload(agent) {
      const header = agentHeader(agent)
      const sessionId = asString(header.id)
      const origin = asString(header.origin)
      rememberHeader(header)
      if (origin !== 'subagent') {
        return {
          session_id: sessionId,
          session_origin: origin,
          parent_session_id: '',
          ancestor_session_ids: [],
        }
      }
      const parent = asString(header.parentSession) || asString(parents.get(sessionId))
      const ancestors = []
      const seen = new Set(sessionId ? [sessionId] : [])
      let current = parent
      while (current && !seen.has(current) && ancestors.length < MAX_ANCESTOR_DEPTH) {
        seen.add(current)
        ancestors.push(current)
        current = asString(parents.get(current))
      }
      return {
        session_id: sessionId,
        session_origin: origin,
        parent_session_id: parent,
        ancestor_session_ids: ancestors,
      }
    },
  }
}

export function parseHookOutput(stdout) {
  const text = String(stdout || '').trim()
  if (!text) return null
  const candidates = [text, ...text.split(/\r?\n/).reverse()]
  for (const candidate of candidates) {
    try {
      const parsed = JSON.parse(candidate)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed
    } catch {
      // try the next candidate
    }
  }
  return null
}

export function messageFromText(text) {
  return Object.freeze({
    id: randomUUID(),
    role: 'user',
    content: Object.freeze([Object.freeze({ type: 'text', text })]),
    source: Object.freeze({ kind: 'truss-hook' }),
  })
}

function spawnHook(config, payload, { cwd, signal } = {}) {
  return new Promise((resolveRun) => {
    if (!config.trussExe || !existsSync(config.trussExe)) {
      resolveRun({ ok: false, error: 'trussExe 不可用: ' + (config.trussExe || '(未配置)') })
      return
    }
    if (!config.dataDir) {
      resolveRun({ ok: false, error: 'dataDir 未配置' })
      return
    }
    const args = ['hook', '--host', 'generic', '--route-by-project', '--data', config.dataDir]
    if (config.instanceDir) args.push('--instance-dir', config.instanceDir)
    let child
    try {
      child = spawn(config.trussExe, args, {
        cwd: cwd || process.cwd(),
        env: process.env,
        stdio: ['pipe', 'pipe', 'pipe'],
        windowsHide: true,
      })
    } catch (error) {
      resolveRun({ ok: false, error: String((error && error.message) || error) })
      return
    }
    let stdout = ''
    let stderr = ''
    let finished = false
    let timer = null
    let onAbort = null
    const finish = (result) => {
      if (finished) return
      finished = true
      if (timer) clearTimeout(timer)
      if (signal && onAbort && typeof signal.removeEventListener === 'function') {
        signal.removeEventListener('abort', onAbort)
      }
      resolveRun(result)
    }
    timer = setTimeout(() => {
      try { child.kill() } catch { /* best effort */ }
      finish({ ok: false, error: 'truss hook 超时' })
    }, config.defaultTimeoutMs)
    if (signal && typeof signal.addEventListener === 'function') {
      onAbort = () => {
        try { child.kill() } catch { /* best effort */ }
        finish({ ok: false, error: 'truss hook 已取消' })
      }
      if (signal.aborted) onAbort()
      else signal.addEventListener('abort', onAbort, { once: true })
    }
    child.stdout.on('data', (chunk) => {
      if (stdout.length < MAX_OUTPUT_BYTES) stdout += chunk.toString('utf8')
    })
    child.stderr.on('data', (chunk) => {
      if (stderr.length < MAX_OUTPUT_BYTES) stderr += chunk.toString('utf8')
    })
    child.on('error', (error) => {
      finish({ ok: false, error: String((error && error.message) || error) })
    })
    child.on('close', (code) => {
      const output = parseHookOutput(stdout)
      if (!output) {
        finish({ ok: false, code, error: 'truss hook 输出不是合法 JSON', stdout, stderr })
        return
      }
      finish({ ok: true, code, output })
    })
    try {
      child.stdin.end(JSON.stringify(payload))
    } catch {
      // The process error/close handlers report the failure.
    }
  })
}

/**
 * Wire Truss hook calls onto DSH extension points. `runHook` is injectable so
 * the pure event/decision mapping can be tested without spawning processes.
 */
export function attach(ctx, config = normalizeConfig({}), lineage = createLineage(), runHook = null) {
  const log = (message) => {
    try { ctx.logger?.warn?.('truss-hooks: ' + message) } catch { /* logging is best effort */ }
  }
  const runner = runHook || ((payload, agent, signal) => spawnHook(config, payload, { cwd: agentCwd(ctx, agent), signal }))
  const call = async (payload, agent, signal) => {
    try {
      return await runner(payload, agent, signal)
    } catch (error) {
      log('hook 执行失败: ' + String((error && error.message) || error))
      return { ok: false, error: String((error && error.message) || error) }
    }
  }

  ctx.on('agent/created', async ({ agent, source, signal } = {}) => {
    try {
      lineage.remember(agent)
      const payload = {
        event: 'session-start',
        source: asString(source),
        cwd: agentCwd(ctx, agent),
        ...lineage.payload(agent),
      }
      const result = await call(payload, agent, signal)
      const context = result?.ok ? result.output?.context : ''
      if (typeof context === 'string' && context.trim() !== '' && typeof agent?.inject === 'function') {
        agent.inject(messageFromText(context))
      }
    } catch (error) {
      log('SessionStart 失败: ' + String((error && error.message) || error))
    }
  })

  ctx.on('tools/pre-execute', async (exec, next) => {
    if (!GUARDED_TOOL.test(String(exec?.name || ''))) return next()
    const payload = {
      event: 'pre-tool',
      tool: exec.name,
      tool_input: exec.arguments,
      tool_use_id: exec.callId,
      cwd: agentCwd(ctx, exec.agent),
      ...lineage.payload(exec.agent),
    }
    const result = await call(payload, exec.agent, exec.signal)
    const output = result?.ok ? result.output : null
    if (output && output.decision === 'block') {
      const reason = typeof output.message === 'string' && output.message.trim() !== ''
        ? output.message
        : 'blocked by Truss hook'
      return { kind: 'deny', reason }
    }
    return next()
  })

  ctx.on('tools/post-execute', async (exec, result, next) => {
    if (!GUARDED_TOOL.test(String(exec?.name || ''))) return next()
    const payload = {
      event: 'post-tool',
      tool: exec.name,
      tool_input: exec.arguments,
      tool_use_id: exec.callId,
      cwd: agentCwd(ctx, exec.agent),
      ...lineage.payload(exec.agent),
    }
    const hookResult = await call(payload, exec.agent, exec.signal)
    const downstream = await next()
    const output = hookResult?.ok ? hookResult.output : null
    const message = output
      ? (typeof output.message === 'string' ? output.message : (typeof output.context === 'string' ? output.context : ''))
      : ''
    if (!message.trim()) return downstream
    const context = messageFromText(message)
    return {
      ...(downstream || { kind: 'accept' }),
      additionalContexts: [context, ...((downstream && downstream.additionalContexts) || [])],
    }
  })

  ctx.on('agent/turn-stopping', async ({ agent, signal } = {}) => {
    try {
      const payload = {
        event: 'stop',
        cwd: agentCwd(ctx, agent),
        ...lineage.payload(agent),
      }
      const result = await call(payload, agent, signal)
      const output = result?.ok ? result.output : null
      if (output && output.decision === 'block') {
        const message = typeof output.message === 'string' && output.message.trim() !== ''
          ? output.message
          : 'active round 尚未 finish'
        if (typeof agent?.steer === 'function') agent.steer(messageFromText(message))
      }
    } catch (error) {
      log('Stop 失败: ' + String((error && error.message) || error))
    }
  })

  ctx.on('subagent/start', (info) => {
    lineage.rememberRun(info)
  })
}

export function apply(ctx, rawConfig = {}) {
  const config = normalizeConfig(rawConfig)
  attach(ctx, config, createLineage())
}

export const __test = {
  attach,
  createLineage,
  normalizeConfig,
  parseHookOutput,
  messageFromText,
  GUARDED_TOOL,
}
