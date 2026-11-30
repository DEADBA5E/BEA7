package beatnet

import (
	"encoding/binary"
	"io/fs"
	"math"
	"path"
	"strings"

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
			return errors.New("beatnet: bad protobuf key")
		}
		b = b[n:]
		fl := pbField{num: int(key >> 3), wire: int(key & 7)}
		switch fl.wire {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return errors.New("beatnet: bad protobuf varint")
			}
			fl.v, b = v, b[n:]
		case 1:
			if len(b) < 8 {
				return errors.New("beatnet: short protobuf fixed64")
			}
			fl.v, b = binary.LittleEndian.Uint64(b), b[8:]
		case 5:
			if len(b) < 4 {
				return errors.New("beatnet: short protobuf fixed32")
			}
			fl.v, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return errors.New("beatnet: bad protobuf length")
			}
			fl.b, b = b[n:n+int(l)], b[n+int(l):]
		default:
			return errors.Newf("beatnet: unsupported protobuf wire type %d", fl.wire)
		}
		if err := f(fl); err != nil {
			return err
		}
	}
	return nil
}

type tensor struct {
	data  []float32
	shape []int
}

func (t tensor) size() int {
	n := 1
	for _, d := range t.shape {
		n *= d
	}
	return n
}

func parseShape(b []byte) ([]int, error) {
	var shape []int
	err := pbFields(b, func(f pbField) error {
		if f.num == 2 {
			return pbFields(f.b, func(g pbField) error {
				if g.num == 1 {
					shape = append(shape, int(int64(g.v)))
				}
				return nil
			})
		}
		return nil
	})
	return shape, err
}

func f32s(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

type bundleEntry struct {
	dtype        int
	offset, size int64
	shape        []int
	shard        int
}

func readBlock(f []byte, off, size uint64) ([]byte, error) {
	if off+size+5 > uint64(len(f)) {
		return nil, errors.New("beatnet: checkpoint index block out of range")
	}
	if f[off+size] != 0 {
		return nil, errors.Newf("beatnet: compressed checkpoint index block (type %d)", f[off+size])
	}
	return f[off : off+size], nil
}

func blockEntries(blk []byte, f func(key, val []byte) error) error {
	if len(blk) < 4 {
		return errors.New("beatnet: short index block")
	}
	nr := binary.LittleEndian.Uint32(blk[len(blk)-4:])
	end := len(blk) - 4 - 4*int(nr)
	if end < 0 {
		return errors.New("beatnet: bad index block restarts")
	}
	var key []byte
	p := blk[:end]
	for len(p) > 0 {
		shared, n1 := binary.Uvarint(p)
		nonShared, n2 := binary.Uvarint(p[n1:])
		vlen, n3 := binary.Uvarint(p[n1+n2:])
		if n1 <= 0 || n2 <= 0 || n3 <= 0 {
			return errors.New("beatnet: bad index block entry")
		}
		p = p[n1+n2+n3:]
		if uint64(len(p)) < nonShared+vlen || shared > uint64(len(key)) {
			return errors.New("beatnet: bad index block entry size")
		}
		key = append(key[:shared], p[:nonShared]...)
		val := p[nonShared : nonShared+vlen]
		p = p[nonShared+vlen:]
		if err := f(key, val); err != nil {
			return err
		}
	}
	return nil
}

func readBundle(fsys fs.FS, prefix string) (map[string]tensor, error) {
	idx, err := fs.ReadFile(fsys, prefix+".index")
	if err != nil {
		return nil, err
	}
	if len(idx) < 48 || binary.LittleEndian.Uint64(idx[len(idx)-8:]) != 0xdb4775248b80fb57 {
		return nil, errors.New("beatnet: not a LevelDB table: " + prefix + ".index")
	}
	foot := idx[len(idx)-48:]
	_, n := binary.Uvarint(foot)
	_, n2 := binary.Uvarint(foot[n:])
	ioff, n3 := binary.Uvarint(foot[n+n2:])
	isz, _ := binary.Uvarint(foot[n+n2+n3:])
	iblk, err := readBlock(idx, ioff, isz)
	if err != nil {
		return nil, err
	}
	entries := map[string]bundleEntry{}
	err = blockEntries(iblk, func(_, h []byte) error {
		off, a := binary.Uvarint(h)
		sz, _ := binary.Uvarint(h[a:])
		blk, err := readBlock(idx, off, sz)
		if err != nil {
			return err
		}
		return blockEntries(blk, func(key, val []byte) error {
			if len(key) == 0 {
				return nil
			}
			var e bundleEntry
			err := pbFields(val, func(f pbField) error {
				switch f.num {
				case 1:
					e.dtype = int(f.v)
				case 2:
					s, err := parseShape(f.b)
					e.shape = s
					return err
				case 3:
					e.shard = int(f.v)
				case 4:
					e.offset = int64(f.v)
				case 5:
					e.size = int64(f.v)
				case 7:
					return errors.New("beatnet: sliced checkpoint tensors are not supported")
				}
				return nil
			})
			entries[string(key)] = e
			return err
		})
	})
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(fsys, prefix+".data-00000-of-00001")
	if err != nil {
		return nil, err
	}
	out := map[string]tensor{}
	for k, e := range entries {
		if e.dtype != 1 || e.shard != 0 {
			continue
		}
		if e.offset < 0 || e.offset+e.size > int64(len(data)) {
			return nil, errors.New("beatnet: checkpoint tensor out of range: " + k)
		}
		t := tensor{data: f32s(data[e.offset : e.offset+e.size]), shape: e.shape}
		if t.size() != len(t.data) {
			return nil, errors.New("beatnet: checkpoint tensor size mismatch: " + k)
		}
		out[k] = t
	}
	return out, nil
}

func graphFloatConsts(fsys fs.FS, path string, keep func(string) bool) (map[string]tensor, error) {
	b, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, err
	}
	out := map[string]tensor{}
	node := func(nb []byte) error {
		var name, op string
		var val []byte
		if err := pbFields(nb, func(f pbField) error {
			switch f.num {
			case 1:
				name = string(f.b)
			case 2:
				op = string(f.b)
			case 5:
				var k string
				var v []byte
				pbFields(f.b, func(g pbField) error {
					if g.num == 1 {
						k = string(g.b)
					} else if g.num == 2 {
						v = g.b
					}
					return nil
				})
				if k == "value" {
					val = v
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if op != "Const" || val == nil || !keep(name) {
			return nil
		}
		var t tensor
		var dtype int
		var content []byte
		var floats []float32
		err := pbFields(val, func(f pbField) error {
			if f.num != 8 {
				return nil
			}
			return pbFields(f.b, func(g pbField) error {
				switch g.num {
				case 1:
					dtype = int(g.v)
				case 2:
					s, err := parseShape(g.b)
					t.shape = s
					return err
				case 4:
					content = g.b
				case 5:
					if g.wire == 2 {
						floats = append(floats, f32s(g.b)...)
					} else {
						floats = append(floats, math.Float32frombits(uint32(g.v)))
					}
				}
				return nil
			})
		})
		if err != nil || dtype != 1 {
			return err
		}
		if content != nil {
			t.data = f32s(content)
		} else if len(floats) == 1 && t.size() > 1 {
			t.data = make([]float32, t.size())
			for i := range t.data {
				t.data[i] = floats[0]
			}
		} else {
			t.data = floats
		}
		if len(t.data) != t.size() {
			return errors.Newf("beatnet: const %s: %d values for shape %v", name, len(t.data), t.shape)
		}
		out[name] = t
		return nil
	}
	err = pbFields(b, func(f pbField) error {
		if f.num != 2 {
			return nil
		}
		return pbFields(f.b, func(g pbField) error {
			if g.num != 2 {
				return nil
			}
			return pbFields(g.b, func(h pbField) error {
				switch h.num {
				case 1:
					return node(h.b)
				case 2:
					return pbFields(h.b, func(l pbField) error {
						if l.num != 1 {
							return nil
						}
						return pbFields(l.b, func(fd pbField) error {
							if fd.num == 3 {
								return node(fd.b)
							}
							return nil
						})
					})
				}
				return nil
			})
		})
	})
	return out, err
}

func readFilterbanks(fsys fs.FS, dir string) ([3]tensor, error) {
	var fb [3]tensor
	cs, err := graphFloatConsts(fsys, path.Join(dir, "saved_model.pb"), func(n string) bool {
		return strings.Contains(n, "filtered_spectrogram_") && strings.HasSuffix(n, "/Const")
	})
	if err != nil {
		return fb, err
	}
	for name, t := range cs {
		if len(t.shape) != 2 {
			continue
		}
		for s := 0; s < 3; s++ {
			if t.shape[0] == 512<<s {
				if fb[s].data != nil && !equalF32(fb[s].data, t.data) {
					return fb, errors.Newf("beatnet: conflicting filterbanks (%s)", name)
				}
				fb[s] = t
			}
		}
	}
	for s := 0; s < 3; s++ {
		if fb[s].data == nil {
			return fb, errors.Newf("beatnet: filterbank for N=%d not found in %s", 1024<<s, dir)
		}
	}
	return fb, nil
}

func equalF32(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Float32bits(a[i]) != math.Float32bits(b[i]) {
			return false
		}
	}
	return true
}
