package model

import (
	"encoding/binary"
	"math"

	"github.com/cockroachdb/errors"
)

type pbField struct {
	b    []byte
	num  int
	v    uint64
	wire int
}

func pbFields(b []byte, f func(pbField) error) error {
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return errors.New("onnx: bad protobuf key")
		}
		b = b[n:]
		fl := pbField{num: int(key >> 3), wire: int(key & 7)}
		switch fl.wire {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return errors.New("onnx: bad protobuf varint")
			}
			fl.v, b = v, b[n:]
		case 1:
			if len(b) < 8 {
				return errors.New("onnx: short fixed64")
			}
			fl.v, b = binary.LittleEndian.Uint64(b), b[8:]
		case 5:
			if len(b) < 4 {
				return errors.New("onnx: short fixed32")
			}
			fl.v, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return errors.New("onnx: bad protobuf length")
			}
			fl.b, b = b[n:n+int(l)], b[n+int(l):]
		default:
			return errors.Newf("onnx: unsupported wire type %d", fl.wire)
		}
		if err := f(fl); err != nil {
			return err
		}
	}
	return nil
}

func (f pbField) ints(dst []int64) ([]int64, error) {
	if f.wire == 0 {
		return append(dst, int64(f.v)), nil
	}
	if f.wire != 2 {
		return dst, errors.New("onnx: bad repeated int64")
	}
	b := f.b
	for len(b) > 0 {
		v, n := binary.Uvarint(b)
		if n <= 0 {
			return dst, errors.New("onnx: bad packed varint")
		}
		dst, b = append(dst, int64(v)), b[n:]
	}
	return dst, nil
}

func (f pbField) floats(dst []float32) ([]float32, error) {
	if f.wire == 5 {
		return append(dst, math.Float32frombits(uint32(f.v))), nil
	}
	if f.wire != 2 || len(f.b)%4 != 0 {
		return dst, errors.New("onnx: bad repeated float")
	}
	for i := 0; i < len(f.b); i += 4 {
		dst = append(dst, math.Float32frombits(binary.LittleEndian.Uint32(f.b[i:])))
	}
	return dst, nil
}

type tensor struct {
	dims  []int64
	float []float32
	name  string
}

type attr struct {
	f       float32
	floats  []float32
	i       int64
	ints    []int64
	s       []byte
	strings [][]byte
}

type node struct {
	attrs           map[string]*attr
	domain          string
	inputs, outputs []string
	name, op        string
}

type graph struct {
	inits   map[string]*tensor
	inputs  []string
	nodes   []*node
	outputs []string
}

const onnxFloat = 1

func parseTensor(b []byte) (*tensor, error) {
	t := &tensor{}
	var dtype int64
	var raw []byte
	err := pbFields(b, func(f pbField) error {
		var err error
		switch f.num {
		case 1:
			t.dims, err = f.ints(t.dims)
		case 2:
			dtype = int64(f.v)
		case 4:
			t.float, err = f.floats(t.float)
		case 8:
			t.name = string(f.b)
		case 9:
			raw = f.b
		case 13:
			return errors.New("onnx: external tensor data not supported")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if dtype != onnxFloat {
		return nil, errors.Newf("onnx: tensor %s: data type %d not supported", t.name, dtype)
	}
	if raw != nil {
		if len(raw)%4 != 0 {
			return nil, errors.New("onnx: bad raw tensor")
		}
		t.float = make([]float32, len(raw)/4)
		for i := range t.float {
			t.float[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
		}
	}
	n := int64(1)
	for _, d := range t.dims {
		n *= d
	}
	if n != int64(len(t.float)) {
		return nil, errors.Newf("onnx: tensor %s: %d values for dims %v", t.name, len(t.float), t.dims)
	}
	return t, nil
}

func parseAttr(b []byte) (string, *attr, error) {
	a := &attr{}
	var name string
	err := pbFields(b, func(f pbField) error {
		var err error
		switch f.num {
		case 1:
			name = string(f.b)
		case 2:
			a.f = math.Float32frombits(uint32(f.v))
		case 3:
			a.i = int64(f.v)
		case 4:
			a.s = f.b
		case 7:
			a.floats, err = f.floats(a.floats)
		case 8:
			a.ints, err = f.ints(a.ints)
		case 9:
			a.strings = append(a.strings, f.b)
		}
		return err
	})
	return name, a, err
}

func parseNode(b []byte) (*node, error) {
	n := &node{attrs: map[string]*attr{}}
	err := pbFields(b, func(f pbField) error {
		switch f.num {
		case 1:
			n.inputs = append(n.inputs, string(f.b))
		case 2:
			n.outputs = append(n.outputs, string(f.b))
		case 3:
			n.name = string(f.b)
		case 4:
			n.op = string(f.b)
		case 5:
			name, a, err := parseAttr(f.b)
			if err != nil {
				return err
			}
			n.attrs[name] = a
		case 7:
			n.domain = string(f.b)
		}
		return nil
	})
	return n, err
}

func valueInfoName(b []byte) (string, error) {
	var name string
	err := pbFields(b, func(f pbField) error {
		if f.num == 1 {
			name = string(f.b)
		}
		return nil
	})
	return name, err
}

func parseModel(b []byte) (*graph, error) {
	var gb []byte
	if err := pbFields(b, func(f pbField) error {
		if f.num == 7 && f.wire == 2 {
			gb = f.b
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if gb == nil {
		return nil, errors.New("onnx: model has no graph")
	}
	g := &graph{inits: map[string]*tensor{}}
	err := pbFields(gb, func(f pbField) error {
		switch f.num {
		case 1:
			n, err := parseNode(f.b)
			if err != nil {
				return err
			}
			g.nodes = append(g.nodes, n)
		case 5:
			t, err := parseTensor(f.b)
			if err != nil {
				return err
			}
			g.inits[t.name] = t
		case 11, 12:
			name, err := valueInfoName(f.b)
			if err != nil {
				return err
			}
			if f.num == 11 {
				g.inputs = append(g.inputs, name)
			} else {
				g.outputs = append(g.outputs, name)
			}
		}
		return nil
	})
	return g, err
}

func (n *node) intsAttr(name string, def []int64) []int64 {
	if a, ok := n.attrs[name]; ok {
		return a.ints
	}
	return def
}

func (n *node) intAttr(name string, def int64) int64 {
	if a, ok := n.attrs[name]; ok {
		return a.i
	}
	return def
}
