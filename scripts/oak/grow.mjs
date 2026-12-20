// Adapted from HappyHackingSpace/site src/lib/oak.ts and spacetime-sim.ts. See LICENSE.md.
// The oak is HHS's history grown as a tree. Every part means something:
//   trunk  time itself, thickening every week like rings
//   limb   a year, and off it a branch for every project that started that year
//   leaf   one merged pull request: a glider-shaped clump at the branch tip as it was then
//   root   a meetup series, a little longer after every meetup
//   acorn  a workshop, hackathon or talk: knowledge that falls and grows elsewhere
export function hash(s) {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++)
    h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return h >>> 0;
}
const TRUNK = 12;
// Where the trunk splits into the year limbs, like an oak's short bole.
const SPLIT = 10;
const GLIDER = [[1, 0], [2, 1], [0, 2], [1, 2], [2, 2]];
const GOLDEN = Math.PI * (3 - Math.sqrt(5));
const unit = (h) => (h % 10007) / 10007;
// A direction on the sphere from a hash, for scattering leaves around a tip.
const scatter = (h) => {
  const u = unit(h) * 2 - 1;
  const a = unit(h >>> 7) * Math.PI * 2;
  const r = Math.sqrt(1 - u * u);
  return [r * Math.cos(a), u, r * Math.sin(a)];
};
// A branch reaches the crown's surface once its project has about this many merges.
const FULL = 60;
const reachOf = (merges) => (merges ? 0.3 + 0.7 * Math.min(1, Math.log2(1 + merges) / Math.log2(1 + FULL)) : 0);
const rootLength = (n) => (n ? 6 + 2.6 * Math.sqrt(n) : 0);
export function growOak(weeks) {
  const n = Math.max(1, weeks.length);
  const born = new Map();
  const put = (x, y, z, part, week) => {
    const k = `${Math.round(x)},${Math.round(y)},${Math.round(z)}`;
    const v = born.get(k);
    // Leaves never replace wood, and earlier growth wins.
    if (v && (v.week <= week || part === 'leaf'))
      return false;
    born.set(k, { x: Math.round(x), y: Math.round(y), z: Math.round(z), part, week });
    return true;
  };
  // Trunk: taller and thicker every week, flaring at the ground like an old oak.
  const age = (w) => w / (n - 1 || 1);
  const trunkTop = (w) => 4 + (TRUNK - 4) * age(w) ** 0.6;
  const trunkR = (w, y) => (1.2 + 2.4 * age(w) ** 0.8) * (1 - (0.3 * y) / TRUNK) + 1.8 * Math.exp(-y / 1.6) * age(w);
  for (let w = 0; w < n; w++) {
    const top = trunkTop(w);
    for (let y = 0; y <= top; y++) {
      const r = trunkR(w, y);
      for (let x = -Math.ceil(r); x <= r; x++)
        for (let z = -Math.ceil(r); z <= r; z++)
          if (x * x + z * z <= r * r)
            put(x, y, z, 'trunk', w);
    }
  }
  const byRepo = new Map();
  weeks.forEach((wk, w) => wk.seeds.filter(s => s.kind === 'merge').forEach(s => {
    const list = byRepo.get(s.repo) ?? [];
    list.push({ week: w });
    byRepo.set(s.repo, list);
  }));
  const repos = [...byRepo.entries()].sort((a, b) => a[1][0].week - b[1][0].week);
  const yearOf = (w) => new Date(weeks[w].start).getUTCFullYear();
  const years = [...new Set(repos.map(([, m]) => yearOf(m[0].week)))];
  const at = (l, s) => [l.a[0] + l.d[0] * s, l.a[1] + l.d[1] * s + l.lift * s * s, l.a[2] + l.d[2] * s];
  const dir = (phi, theta) => [Math.cos(theta) * Math.cos(phi), Math.sin(theta), Math.cos(theta) * Math.sin(phi)];
  const wood = (l, from, r0, r1, bornAt, part) => {
    for (let s = from; s <= l.L; s += 0.5) {
      const p = at(l, s);
      const r = Math.max(0.5, r0 + ((r1 - r0) * s) / l.L);
      const w = bornAt(s);
      for (let x = -Math.ceil(r); x <= r; x++)
        for (let y = -Math.ceil(r); y <= r; y++)
          for (let z = -Math.ceil(r); z <= r; z++)
            if (x * x + y * y + z * z <= r * r)
              put(p[0] + x, p[1] + y, p[2] + z, part, w);
    }
  };
  // Every branch grows toward its own spot on a dome, so the crown fills out like
  // an oak's. Each year owns a wedge of the dome sized by how many projects it started.
  const crownR = 9 + 2.2 * Math.sqrt(repos.length);
  const crownH = 0.6 * crownR;
  const crownC = [0, SPLIT + 5, 0];
  const share = (y) => Math.max(repos.filter(([, m]) => yearOf(m[0].week) === y).length, repos.length * 0.15, 1);
  const total = years.reduce((t, y) => t + share(y), 0);
  const wedge = new Map();
  years.reduce((a0, y) => {
    const a1 = a0 + (share(y) / total) * Math.PI * 2;
    wedge.set(y, [a0, a1]);
    return a1;
  }, 0.6);
  const scaffolds = new Map();
  const scaffold = (year) => {
    const mine = repos.filter(([, m]) => yearOf(m[0].week) === year);
    const [a0, a1] = wedge.get(year) ?? [0, Math.PI * 2];
    const phi = (a0 + a1) / 2;
    const L = Math.min(15, 0.5 * crownR);
    const limb = { repo: '', a: [0, SPLIT, 0], d: dir(phi, 0.5), L, lift: 0.006, merges: [], len: () => L };
    // The limb reaches each project's branch the week that project started.
    const starts = mine.length ? mine.map(([, m]) => m[0].week) : [n - 1];
    wood(limb, 0, 2.1, 1.1, s => starts[Math.min(starts.length - 1, Math.floor((s / limb.L) * starts.length))], 'limb');
    const sc = { limb, count: Math.max(1, mine.length), used: 0, a0, a1 };
    scaffolds.set(year, sc);
    return sc;
  };
  years.forEach(scaffold);
  const makeLimb = (repo, merges, year) => {
    const sc = scaffolds.get(year) ?? scaffold(year);
    const k = sc.used++;
    const h = hash(repo);
    const s0 = sc.limb.L * (0.35 + (0.65 * k) / Math.max(1, sc.count));
    const a = at(sc.limb, s0);
    const az = sc.a0 + ((k + 0.2 + 0.6 * unit(h)) / sc.count) * (sc.a1 - sc.a0);
    const tilt = 0.2 + 1.1 * unit(h >>> 5);
    const target = [crownC[0] + crownR * Math.sin(tilt) * Math.cos(az), crownC[1] + crownH * Math.cos(tilt), crownC[2] + crownR * Math.sin(tilt) * Math.sin(az)];
    const span = target.map((t, i) => t - a[i]);
    const far = Math.hypot(...span);
    const limb = {
      repo,
      a,
      d: span.map(v => v / far),
      L: far * reachOf(merges.length),
      lift: 0.004,
      merges,
      len: m => far * reachOf(m)
    };
    return limb;
  };
  repos.forEach(([repo, merges]) => {
    const limb = makeLimb(repo, merges, yearOf(merges[0].week));
    // How long the branch was each week, so every piece of wood knows when it grew.
    const lengthAt = [];
    let k = 0;
    for (let w = 0; w < n; w++) {
      while (k < merges.length && merges[k].week <= w)
        k++;
      lengthAt[w] = limb.len(k);
    }
    const thick = 0.55 + 0.45 * Math.min(1, merges.length / 25);
    wood(limb, 0, 1.15 * thick, 0.5, s => {
      let w = merges[0].week;
      while (w < n - 1 && lengthAt[w] < s)
        w++;
      return w;
    }, 'limb');
    merges.forEach((m, j) => leaf(limb, limb.len(j + 1) * (0.45 + 0.55 * unit(hash(`${repo}#${j}`))), j, m.week));
  });
  function leaf(limb, s, j, week) {
    const p = at(limb, s);
    const h = hash(`${limb.repo}:${j}`);
    const off = scatter(h);
    const r = 1.2 + 2.6 * unit(h >>> 3);
    const c = [p[0] + off[0] * r, p[1] + Math.abs(off[1]) * r * 0.7 + 0.5, p[2] + off[2] * r];
    // The clump is a glider, laid in one of three planes and turned by the hash.
    const plane = (h >>> 11) % 3;
    const fx = h & 1 ? -1 : 1;
    const fy = h & 2 ? -1 : 1;
    for (const [gx, gy] of GLIDER) {
      const u = (gx - 1) * fx;
      const v = (gy - 1) * fy;
      const q = plane === 0 ? [u, v, 0] : plane === 1 ? [u, 0, v] : [0, u, v];
      const cell = [c[0] + q[0], c[1] + q[1], c[2] + q[2]].map(Math.round);
      put(cell[0], cell[1], cell[2], 'leaf', week);
    }
  }
  // Roots: one per meetup series, growing a little after every meetup.
  const series = new Map();
  weeks.forEach((wk, w) => wk.seeds.filter(s => s.kind !== 'merge').forEach(s => s.kind === 'meetup' && series.set(s.title, [...(series.get(s.title) ?? []), w])));
  [...series.entries()]
    .sort((a, b) => b[1].length - a[1].length)
    .forEach(([title, when], k) => {
    const phi = k * GOLDEN + 0.9;
    const L = rootLength(when.length);
    for (let s = 2; s <= L; s += 0.5) {
      let i = 0;
      while (i < when.length - 1 && rootLength(i + 1) < s)
        i++;
      const a = phi + 0.25 * Math.sin(s * 0.35 + k);
      const r = Math.max(0.4, 1.3 - s / L);
      const x = Math.cos(a) * s;
      const z = Math.sin(a) * s;
      for (let dx = -Math.ceil(r); dx <= r; dx++)
        for (let dz = -Math.ceil(r); dz <= r; dz++)
          if (dx * dx + dz * dz <= r * r)
            put(x + dx, 0, z + dz, 'root', when[i]);
    }
  });
  // Acorns on the ground under the crown.
  weeks.forEach((wk, w) => wk.seeds.filter(s => s.kind !== 'merge').forEach(s => {
    if (s.kind === 'meetup')
      return;
    const h = hash(s.slug);
    const a = unit(h) * Math.PI * 2;
    const r = 7 + 20 * Math.sqrt(unit(h >>> 9));
    const x = Math.cos(a) * r;
    const z = Math.sin(a) * r;
    put(x, 0, z, 'acorn', w);
    // A hackathon leaves a bigger acorn.
    if (s.kind === 'hackathon')
      for (const [dx, y, dz] of [[1, 0, 0], [0, 0, 1], [1, 0, 1], [0, 1, 0]])
        put(x + dx, y, z + dz, 'acorn', w);
  }));
  const voxels = [...born.values()].sort((a, b) => a.week - b.week);
  let top = 0;
  let reach = 0;
  for (const v of voxels) {
    top = Math.max(top, v.y);
    reach = Math.max(reach, Math.hypot(v.x, v.z));
  }
  return { voxels, height: top, reach };
}
