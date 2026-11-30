package model

import (
	"sort"

	"github.com/cockroachdb/errors"
)

// ! unsorted: iota values
const (
	modeLeaf = iota
	modeLEQ
	modeLT
	modeGTE
	modeGT
	modeEQ
	modeNEQ
)

type treeNode struct {
	f, t        int32
	feature     int32
	missingTrue bool
	mode        int8
	value       float64
}

type TreeEnsemble struct {
	DOP        int
	maxFeature int
	nodes      []treeNode
	origin     float64
	roots      []int32
}

// ! TreeEnsembleCommon::parallel_N_ (ORT 1.18).
const parallelN = 50

var modes = map[string]int8{
	"BRANCH_EQ":  modeEQ,
	"BRANCH_GT":  modeGT,
	"BRANCH_GTE": modeGTE,
	"BRANCH_LEQ": modeLEQ,
	"BRANCH_LT":  modeLT,
	"BRANCH_NEQ": modeNEQ,
	"LEAF":       modeLeaf,
}

func newTreeEnsemble(g *graph) (*TreeEnsemble, error) {
	var n *node
	for _, x := range g.nodes {
		if x.op == "TreeEnsembleRegressor" {
			if n != nil {
				return nil, errors.New("xgb: several tree ensembles")
			}
			n = x
		}
	}
	if n == nil || len(g.nodes) != 1 {
		return nil, errors.New("xgb: expected a graph with one TreeEnsembleRegressor")
	}
	a := func(name string) *attr {
		if v, ok := n.attrs[name]; ok {
			return v
		}
		return &attr{}
	}
	if s := string(a("post_transform").s); s != "" && s != "NONE" {
		return nil, errors.Newf("xgb: post_transform %s not supported", s)
	}
	if s := string(a("aggregate_function").s); s != "" && s != "SUM" {
		return nil, errors.Newf("xgb: aggregate_function %s not supported", s)
	}
	if nt := n.intAttr("n_targets", 0); nt != 1 {
		return nil, errors.Newf("xgb: n_targets %d not supported", nt)
	}
	for _, k := range []string{"base_values_as_tensor", "nodes_values_as_tensor", "target_weights_as_tensor"} {
		if _, ok := n.attrs[k]; ok {
			return nil, errors.Newf("xgb: %s not supported", k)
		}
	}
	tids, nids, fids := a("nodes_treeids").ints, a("nodes_nodeids").ints, a("nodes_featureids").ints
	nmodes, vals := a("nodes_modes").strings, a("nodes_values").floats
	tn, fn, miss := a("nodes_truenodeids").ints, a("nodes_falsenodeids").ints, a("nodes_missing_value_tracks_true").ints
	nn := len(tids)
	if len(nids) != nn || len(fids) != nn || len(nmodes) != nn || len(vals) != nn || len(tn) != nn || len(fn) != nn ||
		len(miss) > nn {
		return nil, errors.New("xgb: inconsistent node attributes")
	}
	type key struct{ node, tree int64 }
	idx := make(map[key]int32, nn)
	e := &TreeEnsemble{DOP: DefaultDOP, nodes: make([]treeNode, nn)}
	for i := 0; i < nn; i++ {
		k := key{node: nids[i], tree: tids[i]}
		if _, dup := idx[k]; dup {
			return nil, errors.Newf("xgb: duplicate node %v", k)
		}
		idx[k] = int32(i)
		if i == 0 || tids[i] != tids[i-1] {
			e.roots = append(e.roots, int32(i))
		}
	}
	for i := 0; i < nn; i++ {
		nd := &e.nodes[i]
		m, ok := modes[string(nmodes[i])]
		if !ok {
			return nil, errors.Newf("xgb: node mode %q", nmodes[i])
		}
		nd.mode = m
		nd.value = float64(vals[i])
		nd.feature = int32(fids[i])
		nd.missingTrue = i < len(miss) && miss[i] == 1
		if nd.mode != modeLeaf {
			e.maxFeature = max(e.maxFeature, int(fids[i]))
			t, ok1 := idx[key{node: tn[i], tree: tids[i]}]
			f, ok2 := idx[key{node: fn[i], tree: tids[i]}]
			if !ok1 || !ok2 {
				return nil, errors.Newf("xgb: dangling child of node %d", i)
			}
			nd.t, nd.f = t, f
		}
	}
	ttr, tnd, tid, tw := a("target_treeids").ints, a("target_nodeids").ints, a("target_ids").ints, a("target_weights").floats
	if len(tnd) != len(ttr) || len(tid) != len(ttr) || len(tw) != len(ttr) {
		return nil, errors.New("xgb: inconsistent target attributes")
	}
	order := make([]int, len(ttr))
	for i := range order {
		order[i] = i
	}
	// ! A leaf's value is its first target weight in (tree, node, attribute index) order.
	sort.Slice(order, func(x, y int) bool {
		i, j := order[x], order[y]
		if ttr[i] != ttr[j] {
			return ttr[i] < ttr[j]
		}
		if tnd[i] != tnd[j] {
			return tnd[i] < tnd[j]
		}
		return i < j
	})
	seen := make([]bool, nn)
	for _, i := range order {
		p, ok := idx[key{node: tnd[i], tree: ttr[i]}]
		if !ok {
			return nil, errors.New("xgb: weight for missing node")
		}
		if e.nodes[p].mode != modeLeaf || seen[p] {
			continue
		}
		if tid[i] != 0 {
			return nil, errors.Newf("xgb: target id %d", tid[i])
		}
		seen[p] = true
		e.nodes[p].value = float64(tw[i])
	}
	switch bv := a("base_values").floats; {
	case len(bv) == 1:
		e.origin = float64(bv[0])
	case len(bv) > 1:
		return nil, errors.Newf("xgb: %d base values", len(bv))
	}
	return e, nil
}

func (e *TreeEnsemble) leaf(root int32, x []float64) float64 {
	nd := &e.nodes[root]
	for nd.mode != modeLeaf {
		v := x[nd.feature]
		var c bool
		switch nd.mode {
		case modeLEQ:
			c = v <= nd.value
		case modeLT:
			c = v < nd.value
		case modeGTE:
			c = v >= nd.value
		case modeGT:
			c = v > nd.value
		case modeEQ:
			c = v == nd.value
		case modeNEQ:
			c = v != nd.value
		}
		if c || nd.missingTrue && v != v {
			nd = &e.nodes[nd.t]
		} else {
			nd = &e.nodes[nd.f]
		}
	}
	return nd.value
}

// ! TreeEnsembleCommon<double, double, float>::ComputeAgg: per row a double sum of leaf values in
// ! tree order (section D: per-thread partitions merged in thread order when n > 50, DOP > 1 and
// ! there are more trees than DOP), then + base value and one float32 rounding.
func (e *TreeEnsemble) Predict(x []float64, n, width int) ([]float32, error) {
	if n < 0 || len(x) < n*width {
		return nil, errors.Newf("xgb: input %d < %d x %d", len(x), n, width)
	}
	if e.maxFeature >= width {
		return nil, errors.Newf("xgb: feature %d requested, input has %d", e.maxFeature, width)
	}
	out := make([]float32, n)
	dop := max(e.DOP, 1)
	nt := len(e.roots)
	if n > parallelN && dop > 1 && nt > dop {
		threads := min(dop, nt)
		for i := 0; i < n; i++ {
			row := x[i*width : (i+1)*width]
			var s0 float64
			for t := 0; t < threads; t++ {
				st, c := partitionWork(t, threads, nt)
				var s float64
				for _, r := range e.roots[st : st+c] {
					s = s + e.leaf(r, row)
				}
				if t == 0 {
					s0 = s
				} else {
					s0 = s0 + s
				}
			}
			out[i] = float32(s0 + e.origin)
		}
		return out, nil
	}
	for i := 0; i < n; i++ {
		row := x[i*width : (i+1)*width]
		var s float64
		for _, r := range e.roots {
			s = s + e.leaf(r, row)
		}
		out[i] = float32(s + e.origin)
	}
	return out, nil
}
