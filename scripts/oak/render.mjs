// The README can display an animated SVG without a client-side script.
// Render from the same weekly growth model as HappyHackingSpace/site.
import { readFileSync } from 'node:fs'
import { growOak, hash } from './grow.mjs'

const read = file => readFileSync(new URL(file, import.meta.url))
const { merges, events, weeks: count } = JSON.parse(readFileSync(0, 'utf8'))
const weeks = Array.from({ length: count }, (_, w) => ({
  start: Date.parse('2022-06-19T21:00Z') + w * 7 * 86400000, seeds: []
}))
for (const {start, kind, name} of events) {
  const w = Math.max(0, Math.floor((start * 1000 - weeks[0].start) / (7 * 86400000)))
  if (w < count) weeks[w].seeds.push({ kind, title: name, slug: name })
}
for (const {week, repo} of merges) weeks[week].seeds.push({ kind: 'merge', repo })
const { voxels, reach } = growOak(weeks)

// Dimetric projection. Use the same axes for the cubes, their centres,
// and the depth sort. Fit both the crown and the root system in the frame.
const a = 1.03, tilt = 0.19
const cos = Math.cos(a), sin = Math.sin(a), up = Math.cos(tilt), down = Math.sin(tilt)
const projected = voxels.map(v => {
  const z = sin * v.x + cos * v.z
  return { ...v, u: cos * v.x - sin * v.z, v: z * down - v.y * up, depth: z * up + v.y * down }
}).sort((a, b) => a.depth - b.depth)
const low = Math.max(...projected.map(p => p.v))
const high = Math.min(...projected.map(p => p.v))
const radius = Math.max(...projected.map(p => Math.abs(p.u)))
const size = Math.min(10, 332 / (low - high + 1), 241 / (radius + 0.7))
const cx = 810, cy = 198 - size * (low + high) / 2
const f = n => +n.toFixed(2)
const x = f(cos * size * .97), z = f(sin * size * .97), y = f(up * size * .97)
const dy = f(z * down), dz = f(x * down)
const cube = `<g id="v" transform="translate(${f((z-x)/2)} ${f((dz+dy-y)/2)})">
 <path d="M0 0l${x} -${dy}v${y}l-${x} ${dy}zm0 0l-${z} -${dz}v${y}l${z} ${dz}zM0 0l${x} -${dy} -${z} -${dz} -${x} ${dy}z"/>
 <path fill="#110a03" opacity=".25" d="M0 0l${x} -${dy}v${y}l-${x} ${dy}z"/>
 <path fill="#fff8cf" opacity=".23" d="M0 0l${x} -${dy} -${z} -${dz} -${x} ${dy}z"/>
</g>`

const palette = {
  trunk: ['443226','503a27','58432b','654b30'],
  limb: ['4c3825','543d25','61462b','75562f'],
  root: ['473424','503b26','5f472e','795b35'],
  acorn: ['835225','97632b','b77a2a','da992d'],
  leaf: ['905012','a2640f','bb800b','c89409','d29e0b','e6b70d','f2c31c','ffd82b']
}
const occupied = new Set(voxels.map(({ x,y,z }) => [x,y,z].join()))
function block(p) {
  const { x,y,z,part,week } = p
  if (part === 'leaf' && occupied.has([x+1,y,z].join()) && occupied.has([x,y+1,z].join()) && occupied.has([x,y,z+1].join())) return ''
  const h = hash([x,y,z].join())
  const age = week / count
  const level = part === 'leaf' ? Math.max(0, Math.min(7, Math.floor(10*age - 5) + h%4 - 1)) : h%4
  const colour = palette[part][level]
  // Early history forms the trunk. Give the last year's growth room to replay.
  const stage = part === 'trunk' ? Math.floor(y/4) : Math.floor(19 * Math.pow(age, 2.5))
  const shimmer = part === 'leaf' && h%11 === 0 ? ' glow' + h%5 : ''
  return `<use href="#v" x="${f(cx+p.u*size)}" y="${f(cy+p.v*size)}" fill="#${colour}" class="t${stage}${shimmer}"/>`
}
const layers = projected.map(block).filter(Boolean).join('\n')
const timing = Array.from({length:20}, (_, k) =>
  `.t${k}{--delay:${f(k*.13)}s}`).join('\n')
const sparkle = Array.from({length:5}, (_, k) =>
  `.tree .glow${k}{animation:grow .32s var(--delay) ease-out backwards,shine 6.5s ${f(2.7+k*1.23)}s ease-in-out infinite}`).join('\n')

process.stdout.write(`<svg xmlns="http://www.w3.org/2000/svg" width="1080" height="396" viewBox="0 0 1080 396">
<title>Happy hacking · ${count} weeks of HHS · ${merges.length} merged pull requests · ${events.length} events</title>
<desc>Each project grows a branch. Merged pull requests add leaves, meetup series grow roots, and workshops, talks and hackathons drop acorns.</desc>
<style>
@keyframes grow {from{opacity:0;transform:translateY(5px)} to{opacity:1;transform:translateY(0)}}
@keyframes shine {0%,18%,100%{} 8%{fill:#fff4b4}}
@keyframes flare {0%,50%,100%{opacity:.2}25%{opacity:1}}
@media (prefers-reduced-motion: no-preference) {
.tree use{animation:grow .32s var(--delay) ease-out backwards}
${timing}
${sparkle}
.star{animation:flare 4s ease infinite}
}
</style>
<defs>${cube}</defs>
<image width="1080" height="396" href="data:image/jpeg;base64,${read('backdrop.jpg').toString('base64')}"/>
<ellipse cx="${cx}" cy="${f(cy+size/2)}" rx="${f((reach+3)*size)}" ry="${f((reach+3)*size*down)}" fill="#121110" opacity=".75"/>
<path class="star" fill="#ffd82b" d="M613 228h4v-4h3v4h4v3h-4v4h-3v-4h-4zM992 144h3v-4h3v4h3v3h-3v4h-3v-4h-3z"/>
<g class="tree">${layers}</g>
<g transform="translate(${cx-82} ${f(cy+size*down*8-56)})">${read('fox.svg')}</g>
</svg>
`)
