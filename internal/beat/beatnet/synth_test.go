package beatnet

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type lcg struct{ s uint64 }

func (r *lcg) next() uint32 {
	r.s = r.s*6364136223846793005 + 1442695040888963407
	return uint32(r.s >> 32)
}

func (r *lcg) unit() float32 { return float32(int32(r.next())) * 0x1p-31 }

func shaF32(v []float32) string {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func shaText(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

type synthSignal struct {
	kind string
	n    int
}

func synth(s synthSignal) []float32 {
	r := &lcg{s: uint64(s.n)*0x9e3779b97f4a7c15 + uint64(len(s.kind))}
	x := make([]float32, s.n)
	switch s.kind {
	case "clicks":
		for i := range x {
			if k := i % 22050; k < 100 {
				x[i] = float32(0.9 * float32(1-float32(k)/100))
			}
		}
	case "denormal":
		for i := range x {
			x[i] = math.Float32frombits(r.next() & 0x807fffff)
		}
	case "loud":
		for i := range x {
			x[i] = float32(r.unit() * 1e3)
		}
	case "noise":
		for i := range x {
			x[i] = float32(r.unit() * 0.5)
		}
	case "quant":
		for i := range x {
			x[i] = float32(int16(float32(r.unit()*32767))) / 32768
		}
	case "square":
		for i := range x {
			x[i] = 1.5
			if i%100 >= 50 {
				x[i] = -1.5
			}
		}
	case "sweep":
		var phase float32
		for i := range x {
			f := float32(40 + float32(7960*float32(float32(i)/float32(s.n))))
			sn, _ := fp.Sincosf(phase)
			x[i] = float32(0.8 * sn)
			phase = float32(phase + float32(float32(2*math.Pi)*f)/44100)
			if phase > float32(2*math.Pi) {
				phase = float32(phase - float32(2*math.Pi))
			}
		}
	case "tiny":
		for i := range x {
			x[i] = float32(r.unit() * 1e-38)
		}
	}
	return x
}

func kernelInputs(n int, seed uint64, scale float32) []float32 {
	r := &lcg{s: seed}
	x := make([]float32, n)
	for i := range x {
		x[i] = float32(r.unit() * scale)
	}
	return x
}

func fftDigest(n int, scale float32) string {
	x := kernelInputs(n, uint64(n), scale)
	return shaF32(newRFFT(n).forward(x, make([]float32, n)))
}

func strideDigest(f func(float32) float32) string {
	var out []float32
	for x := uint64(0); x < 1<<32; x += 65521 {
		out = append(out, f(math.Float32frombits(uint32(x))))
	}
	for i, v := range out {
		if v != v {
			out[i] = math.Float32frombits(0x7fc00000)
		}
	}
	return shaF32(out)
}

func ftzDigest(op func(a, b float32) float32) string {
	r := &lcg{s: 7}
	out := make([]float32, 1<<14)
	for i := range out {
		a := math.Float32frombits(r.next()&0x80ffffff | 0x00800000*uint32(i%3))
		b := math.Float32frombits(r.next()&0x80ffffff | 0x3c000000*uint32(i%2))
		out[i] = op(a, b)
	}
	return shaF32(out)
}

func planDigest(threads int) string {
	var b strings.Builder
	for _, m := range []int{3, 21, 40, 52, 65} {
		for _, n := range []int{2, 5, 101, 1001, 6001} {
			for _, k := range []int{50, 512, 1024, 2048} {
				p, err := planContraction(m, n, k, threads)
				fmt.Fprintf(&b, "%d %d %d: %d %d %d %d %d %d %d %v", m, n, k, p.m, p.n, p.k, p.bm, p.bn, p.bk, p.threads, err)
				for _, ib := range p.inner {
					fmt.Fprintf(&b, " [%d %d %d %d %d]", ib.k0, ib.k1, ib.bm, ib.bn, ib.bk)
				}
				b.WriteString("\n")
			}
		}
	}
	return shaText(b.String())
}

func contractDigest(m, n, k, threads int) string {
	r := &lcg{s: uint64(m*n*k + threads)}
	w := make([]float32, k*m)
	for i := range w {
		if r.next()%4 == 0 {
			w[i] = r.unit()
		}
	}
	rows := sparseRows(w, k, m, false)
	p, err := planContraction(m, n, k, threads)
	if err != nil {
		return err.Error()
	}
	out := make([]float32, n*m)
	a := make([]float32, k)
	for j := range n {
		for i := range a {
			a[i] = float32(r.unit() * 4)
		}
		p.contractCol(rows, a, j, out[j*m:(j+1)*m])
	}
	return shaF32(out)
}

func gemvDigest(k int) string {
	w := kernelInputs(k*gates, uint64(k), 0.3)
	x := kernelInputs(k, uint64(k)+1, 1)
	res := make([]float32, gates)
	gemvColMajor(w, x, res)
	return shaF32(res)
}
