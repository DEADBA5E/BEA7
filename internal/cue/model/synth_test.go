package model

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
)

type pb []byte

func (b pb) key(num, wire int) pb { return binary.AppendUvarint(b, uint64(num<<3|wire)) }

func (b pb) varint(num int, v uint64) pb { return binary.AppendUvarint(b.key(num, 0), v) }

func (b pb) bytes(num int, s []byte) pb {
	return append(binary.AppendUvarint(b.key(num, 2), uint64(len(s))), s...)
}

func (b pb) str(num int, s string) pb { return b.bytes(num, []byte(s)) }

func (b pb) fixed32(num int, v uint32) pb { return binary.LittleEndian.AppendUint32(b.key(num, 5), v) }

func packedInts(v []int64) []byte {
	var out []byte
	for _, x := range v {
		out = binary.AppendUvarint(out, uint64(x))
	}
	return out
}

func packedFloats(v []float32) []byte {
	var out []byte
	for _, x := range v {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(x))
	}
	return out
}

func pbInts(name string, v ...int64) pb     { return pb(nil).str(1, name).bytes(8, packedInts(v)) }
func pbInt(name string, v int64) pb         { return pb(nil).str(1, name).varint(3, uint64(v)) }
func pbStr(name, v string) pb               { return pb(nil).str(1, name).str(4, v) }
func pbFloats(name string, v ...float32) pb { return pb(nil).str(1, name).bytes(7, packedFloats(v)) }

func pbStrings(name string, v ...string) pb {
	b := pb(nil).str(1, name)
	for _, s := range v {
		b = b.str(9, s)
	}
	return b
}

func onnxNode(op string, in, out []string, attrs ...pb) pb {
	b := pb(nil)
	for _, s := range in {
		b = b.str(1, s)
	}
	for _, s := range out {
		b = b.str(2, s)
	}
	b = b.str(3, op+"_"+out[0]).str(4, op)
	for _, a := range attrs {
		b = b.bytes(5, a)
	}
	return b
}

func onnxTensor(name string, dims []int64, v []float32, raw bool) pb {
	b := pb(nil).bytes(1, packedInts(dims)).varint(2, 1).str(8, name)
	if raw {
		return b.bytes(9, packedFloats(v))
	}
	return b.bytes(4, packedFloats(v))
}

func onnxModel(nodes, inits []pb, input, output string) []byte {
	g := pb(nil)
	for _, n := range nodes {
		g = g.bytes(1, n)
	}
	for _, t := range inits {
		g = g.bytes(5, t)
	}
	g = g.bytes(11, pb(nil).str(1, input)).bytes(12, pb(nil).str(1, output))
	return pb(nil).varint(1, 7).bytes(7, g)
}

func lcgFloats(n int, seed uint32, scale float32) []float32 {
	out := make([]float32, n)
	s := seed
	for i := range out {
		s = s*1664525 + 1013904223
		out[i] = float32(int32(s>>8)-1<<23) / float32(1<<23) * scale
	}
	return out
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}

func tinyCNN() []byte {
	nodes := []pb{
		onnxNode("Identity", []string{"unrelated"}, []string{"ignored"}),
		onnxNode("Unsqueeze", []string{"waveform"}, []string{"u"}, pbInts("axes", 1)),
	}
	var inits []pb
	cur := "u"
	type layer struct{ cin, cout, kw, pad, pool, stride int }
	layers := []layer{{cin: 1, cout: 8, kw: 3, pool: 1, stride: 3}}
	for i := 0; i < 9; i++ {
		layers = append(layers, layer{cin: 8, cout: 8, kw: 3, pad: 1, pool: 3, stride: 1})
	}
	layers = append(layers, layer{cin: 8, cout: 16, kw: 1, pool: 1, stride: 1})
	for i, ly := range layers {
		s := itoa(i)
		w := lcgFloats(ly.cout*ly.cin*ly.kw, uint32(10+i), 0.7)
		b := lcgFloats(ly.cout, uint32(100+i), 0.1)
		inits = append(inits, onnxTensor("w"+s, []int64{int64(ly.cout), int64(ly.cin), int64(ly.kw)}, w, i%2 == 0),
			onnxTensor("b"+s, []int64{int64(ly.cout)}, b, i%2 == 1))
		nodes = append(nodes,
			onnxNode("Conv", []string{cur, "w" + s, "b" + s}, []string{"c" + s}, pbInts("kernel_shape", int64(ly.kw)),
				pbInts("strides", int64(ly.stride)), pbInts("pads", int64(ly.pad), int64(ly.pad)), pbInts("dilations", 1)),
			onnxNode("Relu", []string{"c" + s}, []string{"r" + s}),
			onnxNode("MaxPool", []string{"r" + s}, []string{"p" + s}, pbInts("kernel_shape", int64(ly.pool)),
				pbInts("strides", int64(ly.pool))))
		cur = "p" + s
	}
	nodes = append(nodes, onnxNode("Squeeze", []string{cur}, []string{"features"}))
	return onnxModel(nodes, inits, "waveform", "features")
}

func tinyTrees(trees int) []byte {
	var tids, nids, fids, tn, fn, miss []int64
	var modes []string
	var vals []float32
	var ttr, tnd, tid []int64
	var tw []float32
	ops := []string{"BRANCH_LT", "BRANCH_LEQ", "BRANCH_GTE", "BRANCH_GT", "BRANCH_EQ", "BRANCH_NEQ"}
	for t := 0; t < trees; t++ {
		th := lcgFloats(3, uint32(200+t), 1)
		for n, op := range []string{ops[t%6], ops[(t+1)%6], ops[(t+2)%6], "LEAF", "LEAF", "LEAF", "LEAF"} {
			tids, nids, modes = append(tids, int64(t)), append(nids, int64(n)), append(modes, op)
			if n < 3 {
				fids, vals = append(fids, int64((t*3+n)%5)), append(vals, th[n])
				tn, fn = append(tn, int64(2*n+1)), append(fn, int64(2*n+2))
			} else {
				fids, vals = append(fids, 0), append(vals, float32(n)*0.01)
				tn, fn = append(tn, 0), append(fn, 0)
			}
			miss = append(miss, int64((t+n)%2))
		}
		for n := 3; n < 7; n++ {
			if t == 2 && n == 4 {
				continue
			}
			ttr, tnd, tid = append(ttr, int64(t)), append(tnd, int64(n)), append(tid, 0)
			tw = append(tw, lcgFloats(1, uint32(300+t*7+n), 0.25)[0])
		}
		ttr, tnd, tid, tw = append(ttr, int64(t)), append(tnd, 3), append(tid, 0), append(tw, 9)
	}
	node := onnxNode("TreeEnsembleRegressor", []string{"input"}, []string{"variable"},
		pbStr("aggregate_function", "SUM"), pbFloats("base_values", 0.5), pbInt("n_targets", 1),
		pbInts("nodes_falsenodeids", fn...), pbInts("nodes_featureids", fids...), pbInts("nodes_missing_value_tracks_true", miss...),
		pbStrings("nodes_modes", modes...), pbInts("nodes_nodeids", nids...), pbInts("nodes_treeids", tids...),
		pbInts("nodes_truenodeids", tn...), pbFloats("nodes_values", vals...), pbStr("post_transform", "NONE"),
		pbInts("target_ids", tid...), pbInts("target_nodeids", tnd...), pbInts("target_treeids", ttr...),
		pbFloats("target_weights", tw...))
	return onnxModel([]pb{node}, nil, "input", "variable")
}

func treeInput(n, width int) []float64 {
	f := lcgFloats(n*width, 77, 1.5)
	x := make([]float64, len(f))
	for i, v := range f {
		x[i] = float64(v)
		if i%17 == 3 {
			x[i] = math.NaN()
		}
	}
	return x
}

func digest32(v []float32) string {
	b := make([]byte, 0, 4*len(v))
	for _, f := range v {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(f))
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func rangesString(r []colRange) string {
	s := ""
	for _, x := range r {
		s += itoa(x.n0) + "-" + itoa(x.n1) + ":"
		for i, c := range x.chunks {
			if i > 0 {
				s += ","
			}
			s += itoa(c)
		}
		s += " "
	}
	return s
}
