package main

// Conway's Game of Life, the motion the site is built from.

type field struct {
	w, h  int
	cells []bool
}

func newField(w, h int) field { return field{w, h, make([]bool, w*h)} }

func (f field) at(x, y int) bool { return f.cells[((y+f.h)%f.h)*f.w+(x+f.w)%f.w] }

func (f field) set(x, y int) { f.cells[((y+f.h)%f.h)*f.w+(x+f.w)%f.w] = true }

// step advances one generation on a torus, so patterns wrap at the edges.
func (f field) step() field {
	out := newField(f.w, f.h)
	for y := 0; y < f.h; y++ {
		for x := 0; x < f.w; x++ {
			n := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if (dx != 0 || dy != 0) && f.at(x+dx, y+dy) {
						n++
					}
				}
			}
			out.cells[y*f.w+x] = n == 3 || (n == 2 && f.at(x, y))
		}
	}
	return out
}

func (f field) equal(g field) bool {
	for i := range f.cells {
		if f.cells[i] != g.cells[i] {
			return false
		}
	}
	return true
}

// gliderField places gliders heading the same way, far enough apart that they
// never meet. On a square torus of side n they are back where they started
// after 4n generations, so the animation loops without a seam.
func gliderField(n int, at [][2]int) field {
	f := newField(n, n)
	for _, p := range at {
		for _, c := range [][2]int{{1, 0}, {2, 1}, {0, 2}, {1, 2}, {2, 2}} {
			f.set(p[0]+c[0], p[1]+c[1])
		}
	}
	return f
}

// toolSeed is the site's ToolCard seed (src/components/home/tool-card.tsx):
// a mirrored 9x9 pattern hashed from the tool's name, so each tool keeps the
// same shape on GitHub as on happyhacking.space.
func toolSeed(name string) field {
	const n = 9
	f := newField(n, n)
	h := uint32(2166136261)
	for _, c := range name {
		h = (h ^ uint32(c)) * 16777619
	}
	for y := 2; y < n-2; y++ {
		for x := 2; x <= 4; x++ {
			h = (h ^ (h >> 13)) * 1274126177
			if h%100 < 52 {
				f.cells[y*n+x] = true
				f.cells[y*n+n-1-x] = true
			}
		}
	}
	return f
}
