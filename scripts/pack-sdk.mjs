import { execFileSync } from 'node:child_process'
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const [, , tag, output = 'dist/assets'] = process.argv
if (!/^v\d+\.\d+\.\d+(-(alpha|beta|rc)\.\d+)?$/.test(tag)) throw new Error('Expected a release tag')
const version = tag.slice(1)
const staging = mkdtempSync(join(tmpdir(), 'flow-pack-'))
try {
  for (const dir of ['typescript', 'nuxt']) {
    const source = join('sdk', dir)
    const cwd = join(staging, dir)
    const pkg = JSON.parse(readFileSync(join(source, 'package.json'), 'utf8'))
    pkg.version = version
    pkg.repository = { type: 'git', url: 'git+https://github.com/crumbleerp/flow.git', directory: source }
    delete pkg.devDependencies
    delete pkg.scripts
    if (dir === 'nuxt') pkg.dependencies['@crumbleerp/flow'] = version
    cpSync(join(source, 'dist'), join(cwd, 'dist'), { recursive: true })
    cpSync('LICENSE', join(cwd, 'LICENSE'))
    cpSync('docs/clients.md', join(cwd, 'README.md'))
    writeFileSync(join(cwd, 'package.json'), JSON.stringify(pkg, null, 2))
    const [packed] = JSON.parse(execFileSync('npm', [
      'pack', '--json', '--ignore-scripts', '--pack-destination', resolve(output),
    ], { cwd, encoding: 'utf8' }))
    for (const entry of Object.values(pkg.exports['.'])) {
      if (!packed.files.some(file => file.path === entry.slice(2))) throw new Error('Missing ' + entry)
    }
    console.log(packed.filename)
  }
} finally {
  rmSync(staging, { recursive: true, force: true })
}
