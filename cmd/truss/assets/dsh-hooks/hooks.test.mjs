// 本文件（hooks.test.mjs）：DSH 原生 hook 插件的事件映射、血缘与决策回归测试。
// 运行：node cmd/truss/assets/dsh-hooks/hooks.test.mjs
//
// truss: v2.7.10-alpha

import assert from 'node:assert/strict'
import { __test } from './index.js'

const { attach, createLineage, normalizeConfig, parseHookOutput, messageFromText, GUARDED_TOOL } = __test

function agent(id, { parentSession = '', origin = '', cwd = 'C:/work/project' } = {}) {
  const header = { id, cwd }
  if (parentSession) header.parentSession = parentSession
  if (origin) header.origin = origin
  const injected = []
  const steered = []
  return {
    session: { header },
    injected,
    steered,
    inject(message) { injected.push(message) },
    steer(message) { steered.push(message) },
  }
}

function fakeCtx() {
  const handlers = new Map()
  return {
    handlers,
    on(event, listener) { handlers.set(event, listener) },
    get() { return undefined },
    logger: { warn() {} },
  }
}

function setup(runHook) {
  const ctx = fakeCtx()
  const lineage = createLineage()
  attach(ctx, normalizeConfig({}), lineage, runHook)
  return { ctx, lineage }
}

async function main() {
  // --- tool matcher ---
  assert.ok(GUARDED_TOOL.test('apply_patch'))
  assert.ok(GUARDED_TOOL.test('Write'))
  assert.ok(GUARDED_TOOL.test('edit_file'))
  assert.ok(!GUARDED_TOOL.test('pwsh'))
  assert.ok(!GUARDED_TOOL.test('read'))

  // --- lineage: parent -> two children isolation + nested chain ---
  const lineage = createLineage()
  const root = agent('root')
  const childA = agent('child-a', { parentSession: 'root', origin: 'subagent' })
  const childB = agent('child-b', { parentSession: 'root', origin: 'subagent' })
  const grandchild = agent('grandchild', { parentSession: 'child-a', origin: 'subagent' })
  const side = agent('side', { parentSession: 'root', origin: 'side' })
  lineage.remember(root)
  lineage.remember(childA)
  lineage.remember(childB)
  lineage.remember(grandchild)
  lineage.remember(side)
  const rootPayload = lineage.payload(root)
  assert.equal(rootPayload.parent_session_id, '')
  assert.equal(rootPayload.session_origin, '')
  assert.deepEqual(rootPayload.ancestor_session_ids, [])
  const childPayload = lineage.payload(childA)
  assert.equal(childPayload.parent_session_id, 'root')
  assert.equal(childPayload.session_origin, 'subagent')
  assert.deepEqual(childPayload.ancestor_session_ids, ['root'])
  const grandchildPayload = lineage.payload(grandchild)
  assert.deepEqual(grandchildPayload.ancestor_session_ids, ['child-a', 'root'])
  const sidePayload = lineage.payload(side)
  assert.equal(sidePayload.session_origin, 'side')
  assert.deepEqual(sidePayload.ancestor_session_ids, [])

  // --- SessionStart injection keeps lineage fields in the payload ---
  const calls = []
  const rootAgent = agent('root')
  const childAgent = agent('child-a', { parentSession: 'root', origin: 'subagent' })
  const hookCtx = setup(async (payload) => {
    calls.push(payload)
    return { ok: true, output: { decision: 'allow', event: 'session-start', context: '继承父会话 round r1' } }
  })
  await hookCtx.ctx.handlers.get('agent/created')({ agent: rootAgent, source: 'startup' })
  await hookCtx.ctx.handlers.get('agent/created')({ agent: childAgent, source: 'startup' })
  const childStart = calls.find((p) => p.session_id === 'child-a')
  assert.ok(childStart, 'child SessionStart must call truss hook')
  assert.equal(childStart.event, 'session-start')
  assert.equal(childStart.parent_session_id, 'root')
  assert.deepEqual(childStart.ancestor_session_ids, ['root'])
  assert.equal(childStart.session_origin, 'subagent')
  assert.equal(childStart.cwd, 'C:/work/project')
  assert.equal(childAgent.injected.length, 1)
  assert.equal(childAgent.injected[0].role, 'user')
  assert.equal(childAgent.injected[0].content[0].text, '继承父会话 round r1')
  assert.equal(childAgent.injected[0].source.kind, 'truss-hook')

  // --- PreToolUse: guarded edit deny / allow; non-guarded bypasses hook ---
  let decisionOutput = { decision: 'block', event: 'pre-tool', message: '项目已有其他会话的 active write round' }
  const preCalls = []
  const pre = setup(async (payload) => {
    preCalls.push(payload)
    return { ok: true, output: decisionOutput }
  })
  let nextCalled = 0
  const next = async () => { nextCalled++; return { kind: 'allow' } }
  const deny = await pre.ctx.handlers.get('tools/pre-execute')({
    name: 'apply_patch', arguments: { path: 'a.txt' }, callId: 'c1', agent: rootAgent,
  }, next)
  assert.deepEqual(deny, { kind: 'deny', reason: '项目已有其他会话的 active write round' })
  assert.equal(nextCalled, 0)
  assert.equal(preCalls[0].event, 'pre-tool')
  assert.equal(preCalls[0].tool, 'apply_patch')
  decisionOutput = { decision: 'allow', event: 'pre-tool' }
  const allowed = await pre.ctx.handlers.get('tools/pre-execute')({
    name: 'apply_patch', arguments: {}, callId: 'c2', agent: childAgent,
  }, next)
  assert.equal(allowed.kind, 'allow')
  assert.equal(nextCalled, 1)
  const childPre = preCalls[1]
  assert.equal(childPre.parent_session_id, 'root')
  assert.deepEqual(childPre.ancestor_session_ids, ['root'])
  const bypass = await pre.ctx.handlers.get('tools/pre-execute')({ name: 'read', agent: rootAgent }, next)
  assert.equal(bypass.kind, 'allow')
  assert.equal(preCalls.length, 2)

  // --- PostToolUse: reminder becomes additionalContexts ---
  const post = setup(async () => ({
    ok: true,
    output: { decision: 'allow', event: 'post-tool', message: '修改后请用 truss run 验证' },
  }))
  const postDecision = await post.ctx.handlers.get('tools/post-execute')(
    { name: 'Edit', arguments: {}, callId: 'c3', agent: rootAgent },
    {},
    async () => ({ kind: 'accept' }),
  )
  assert.equal(postDecision.kind, 'accept')
  assert.equal(postDecision.additionalContexts.length, 1)
  assert.equal(postDecision.additionalContexts[0].content[0].text, '修改后请用 truss run 验证')
  assert.equal(postDecision.additionalContexts[0].source.kind, 'truss-hook')

  // --- Stop: block becomes agent.steer ---
  const stopAgent = agent('child-a', { parentSession: 'root', origin: 'subagent' })
  const stop = setup(async (payload) => {
    assert.equal(payload.event, 'stop')
    assert.deepEqual(payload.ancestor_session_ids, ['root'])
    return { ok: true, output: { decision: 'block', event: 'stop', message: 'active round 尚未 finish' } }
  })
  await stop.ctx.handlers.get('agent/turn-stopping')({ agent: stopAgent })
  assert.equal(stopAgent.steered.length, 1)
  assert.equal(stopAgent.steered[0].content[0].text, 'active round 尚未 finish')

  // --- parseHookOutput accepts valid JSON and rejects garbage ---
  assert.deepEqual(parseHookOutput('{"decision":"allow"}'), { decision: 'allow' })
  assert.equal(parseHookOutput('not json'), null)
  assert.equal(parseHookOutput(''), null)

  // --- message shape ---
  const msg = messageFromText('hello')
  assert.equal(msg.role, 'user')
  assert.equal(typeof msg.id, 'string')
  assert.ok(msg.id.length > 0)
  assert.deepEqual(msg.content, [{ type: 'text', text: 'hello' }])

  console.log('DSH_HOOKS_JS_TEST_OK')
}

main().catch((error) => {
  console.error(error && error.stack || error)
  process.exit(1)
})
