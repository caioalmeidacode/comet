package video

import "lookingglass/internal/pixels"

const (
	yr, yg, yb = 47, 157, 16
	ur, ug, ub = -26, -87, 112
	vr, vg, vb = 112, -102, -10
)

func NV12(bgra []byte, w, h, stride int, dst []byte) {
	uv := dst[w*h:]
	pixels.ParallelRows(h/2, func(r0, r1 int) {
		for r := r0; r < r1; r++ {
			y0 := r * 2
			for x := 0; x < w; x += 2 {
				var sb, sg, sr int
				for dy := 0; dy < 2; dy++ {
					row := bgra[(y0+dy)*stride:]
					out := dst[(y0+dy)*w:]
					for dx := 0; dx < 2; dx++ {
						p := (x + dx) * 4
						b, g, rr := int(row[p]), int(row[p+1]), int(row[p+2])
						out[x+dx] = uint8((yr*rr+yg*g+yb*b+128)>>8 + 16)
						sb, sg, sr = sb+b, sg+g, sr+rr
					}
				}
				sb, sg, sr = sb/4, sg/4, sr/4
				uv[r*w+x] = uint8((ur*sr+ug*sg+ub*sb+128)>>8 + 128)
				uv[r*w+x+1] = uint8((vr*sr+vg*sg+vb*sb+128)>>8 + 128)
			}
		}
	})
}
