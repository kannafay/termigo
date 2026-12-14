// Run the codec once per batch. The build verifies every decoded RGBA byte.
import { readFileSync } from 'node:fs'
import { init } from '@jsquash/oxipng/optimise.js'

const wasm = new URL('./codec/pkg/squoosh_oxipng_bg.wasm', import.meta.resolve('@jsquash/oxipng/optimise.js'))
const { optimise } = await init(readFileSync(wasm))
const images = JSON.parse(readFileSync(0, 'utf8'))
for (const [name, data] of Object.entries(images)) {
  const png = Buffer.from(data, 'base64')
  // Leave interlacing and alpha optimisation off, including RGB under alpha=0.
  const result = optimise(png, png.length > 512 * 1024 ? 4 : 6, false, false)
  if (result.length < png.length) images[name] = Buffer.from(result).toString('base64')
}
process.stdout.write(JSON.stringify(images))
