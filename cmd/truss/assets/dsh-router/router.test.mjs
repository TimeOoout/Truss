// Node 侧路由契约测试：加载与 Go 相同的 truss.dsh-route/v1 fixture。
//
// 运行：node cmd/truss/assets/dsh-router/router.test.mjs
// 修改 index.js 的路由规则时必须同步更新 Go 测试与 fixture。

import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const repoRoot = resolve(here, '../../../..')
const fixturePath = join(repoRoot, 'internal/services/dshroute/testdata/dsh-route/cases.json')
const routerSourcePath = join(here, 'index.js')
const fixture = JSON.parse(readFileSync(fixturePath, 'utf8'))

if (fixture.schema !== 'truss.dsh-route/v1') {
  throw new Error(`fixture schema=${JSON.stringify(fixture.schema)}，需要 truss.dsh-route/v1`)
}

function absFor(root, p) {
  if (p === undefined || p === null || String(p).trim() === '') return ''
  const value = String(p)
  return isAbsolute(value) ? resolve(value) : resolve(root, value)
}

function ensureFile(path) {
  if (!path || existsSync(path)) return
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, 'exe')
}

function samePath(a, b) {
  if (process.platform === 'win32') return a.toLowerCase() === b.toLowerCase()
  return a === b
}

// Copy the real router next to a stub mcp-client so it can be imported without
// depending on the DSH installation (the router only uses the client in apply).
const loadRoot = mkdtempSync(join(tmpdir(), 'truss-router-test-'))
writeFileSync(join(loadRoot, 'router.mjs'), readFileSync(routerSourcePath))
const stubPkg = join(loadRoot, 'node_modules', '@deepseek-ai', 'dsh-mcp-client')
mkdirSync(stubPkg, { recursive: true })
writeFileSync(join(stubPkg, 'package.json'), JSON.stringify({
  name: '@deepseek-ai/dsh-mcp-client', version: '0.0.0', type: 'module', main: 'index.mjs',
}))
writeFileSync(join(stubPkg, 'index.mjs'), [
  "export const name = 'mcp-client'",
  'export const inject = []',
  'export const Config = {}',
  'export function apply() {}',
  '',
].join('\n'))
const router = await import(pathToFileURL(join(loadRoot, 'router.mjs')).href)

async function runCase(tc) {
  const root = mkdtempSync(join(tmpdir(), 'truss-dsh-route-'))
  const previousEnv = {}
  try {
    for (const dir of tc.dirs || []) mkdirSync(absFor(root, dir), { recursive: true })
    ensureFile(absFor(root, 'bin/truss.exe'))
    for (const [rel, value] of Object.entries(tc.files || {})) {
      const path = absFor(root, rel)
      mkdirSync(dirname(path), { recursive: true })
      writeFileSync(path, typeof value === 'string' ? value : JSON.stringify(value, null, 2) + '\n')
    }

    const env = { ...(tc.env || {}) }
    const registryDir = env.TRUSS_INSTANCE_DIR ? absFor(root, env.TRUSS_INSTANCE_DIR) : absFor(root, 'registry')
    env.TRUSS_INSTANCE_DIR = registryDir
    mkdirSync(registryDir, { recursive: true })
    for (const [key, value] of Object.entries(env)) {
      previousEnv[key] = process.env[key]
      process.env[key] = value
    }

    if (tc.options?.defaultTrussExe) ensureFile(absFor(root, tc.options.defaultTrussExe))

    for (const inst of tc.registry || []) {
      const notCreated = new Set(inst.notCreated || [])
      const exeAbs = absFor(root, inst.exe)
      if (!notCreated.has('exe')) ensureFile(exeAbs)
      const dataAbs = absFor(root, inst.dataDir)
      if (!notCreated.has('dataDir')) mkdirSync(dataAbs, { recursive: true })
      for (const [i, relProject] of (inst.projects || []).entries()) {
        const projectAbs = absFor(root, relProject)
        mkdirSync(join(projectAbs, 'truss.project'), { recursive: true })
        const projectEntryDir = join(dataAbs, 'projects', `p${i + 1}`)
        mkdirSync(projectEntryDir, { recursive: true })
        writeFileSync(join(projectEntryDir, 'root.txt'), projectAbs + '\n')
      }
      const entry = {
        schema: 'truss.instance/v1',
        id: inst.id,
        exe: exeAbs,
        dataDir: dataAbs,
        updatedAt: inst.updatedAt || '2026-12-30T00:00:00Z',
      }
      if (inst.workspace) entry.workspace = absFor(root, inst.workspace)
      if (inst.addr) entry.addr = inst.addr
      if (inst.pid) entry.pid = inst.pid
      if (inst.version) entry.version = inst.version
      writeFileSync(join(registryDir, `${inst.id}.json`), JSON.stringify(entry, null, 2) + '\n')
    }

    const options = {
      healthCheck: async (entry) => {
        const health = tc.health && tc.health[entry.addr]
        return health || { alive: false }
      },
    }
    if (tc.options?.defaultTrussExe) options.defaultTrussExe = absFor(root, tc.options.defaultTrussExe)
    if (tc.options?.allowWriteByDefault !== undefined) options.allowWriteByDefault = tc.options.allowWriteByDefault

    let route
    let err
    try {
      route = await router.resolveSessionRouteAsync(absFor(root, tc.cwd), options)
    } catch (error) {
      err = error
    }

    const expect = tc.expect
    if (expect.decision === 'error') {
      if (!err) throw new Error(`期望错误（含 ${JSON.stringify(expect.errorContains || [])}），实际 route=${JSON.stringify(route)}`)
      for (const part of expect.errorContains || []) {
        if (!err.message.includes(part)) throw new Error(`错误 ${JSON.stringify(err.message)} 不包含 ${JSON.stringify(part)}`)
      }
      return
    }
    if (err) throw new Error(`未期望的错误: ${err.message}`)
    const decision = route?.skip ? 'skip' : 'route'
    if (expect.decision === 'skip') {
      if (decision !== 'skip') throw new Error(`期望 skip，实际 route=${JSON.stringify(route)}`)
      return
    }
    if (expect.decision !== 'route' || decision !== 'route') {
      throw new Error(`期望 decision=${expect.decision}，实际 ${decision} route=${JSON.stringify(route)}`)
    }
    const relOut = (p) => (p ? relative(root, p).split(sep).join('/') : '')
    if (route.source !== expect.source) throw new Error(`source=${route.source} want ${expect.source}`)
    for (const field of ['projectDir', 'dataDir', 'trussExe']) {
      const got = relOut(route[field])
      if (!samePath(got, expect[field])) throw new Error(`${field}=${JSON.stringify(got)} want ${JSON.stringify(expect[field])}`)
    }
    if (route.allowWrite !== expect.allowWrite) {
      throw new Error(`allowWrite=${route.allowWrite} want ${expect.allowWrite}`)
    }
  } finally {
    for (const [key, value] of Object.entries(previousEnv)) {
      if (value === undefined) delete process.env[key]
      else process.env[key] = value
    }
    rmSync(root, { recursive: true, force: true })
  }
}

let failures = 0
for (const tc of fixture.cases) {
  try {
    await runCase(tc)
  } catch (error) {
    failures++
    console.error(`FAIL ${tc.name}: ${error instanceof Error ? error.message : String(error)}`)
  }
}
rmSync(loadRoot, { recursive: true, force: true })

if (failures > 0) {
  console.error(`router-js-tests: ${failures}/${fixture.cases.length} failed`)
  process.exit(1)
}
console.log(`router-js-tests: OK (${fixture.cases.length} cases)`)
