import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(scriptDir, '../..')
const consoleDir = path.join(frontendDir, 'apps', 'console')
const domainToRemove = process.argv[2] || 'video'

console.log(`Verifying physical removability of domain "${domainToRemove}"...`)

const env = {
  ...process.env,
  DOKIDOKI_EXCLUDE_DOMAINS: domainToRemove,
}

const nuxtCli = path.join(consoleDir, 'node_modules', 'nuxt', 'bin', 'nuxt.mjs')
execFileSync(process.execPath, [nuxtCli, 'build'], {
  cwd: consoleDir,
  env,
  stdio: 'inherit',
})

// Verify zero output chunk filenames or bundled manifest IDs reference the excluded domain
const clientAssetsDir = path.join(consoleDir, '.output', 'public', '_nuxt')
if (!fs.existsSync(clientAssetsDir)) {
  console.error(`Physical removal proof FAILED: missing built output directory ${clientAssetsDir}`)
  process.exit(1)
}
const files = fs.readdirSync(clientAssetsDir).filter(f => f.endsWith('.js'))
const leakedChunks = files.filter(f => f.toLowerCase().includes(`domain-${domainToRemove}`))
if (leakedChunks.length > 0) {
  console.error(`Physical removal proof FAILED: excluded domain chunks leaked into build output: ${leakedChunks.join(', ')}`)
  process.exit(1)
}

const manifestNeedle = `"domain.${domainToRemove}"`
for (const file of files) {
  const contents = fs.readFileSync(path.join(clientAssetsDir, file), 'utf8')
  if (contents.includes(manifestNeedle)) {
    console.error(`Physical removal proof FAILED: excluded domain manifest ID ${manifestNeedle} found in bundle ${file}`)
    process.exit(1)
  }
}

console.log(`Physical removal proof PASSED: console builds cleanly with domain "${domainToRemove}" removed (${files.length} JS assets scanned, zero chunks or manifest references).`)
