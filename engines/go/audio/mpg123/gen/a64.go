// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Translates rekordbox's bundled arm64 dct36, dct12 and dct64 (mpg123 1.15.3 layer3.c and
// ! dct64.c, copyright the mpg123 project; see ../LICENSE) into straight-line Go.

package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/cockroachdb/errors"
)

type insn struct {
	addr uint64
	args string
	op   string
	raw  string
}

type symbol struct {
	addr uint64
	name string
}

type xval struct {
	base string
	kind byte
	n    int64
}

type word struct {
	expr string
	kind byte
	x    xval
}

type stmt struct {
	def  bool
	expr string
	name string
}

type function struct {
	args  []string
	insns []insn
	name  string
	sig   string
	sym   string
}

type machine struct {
	args  []string
	ca    xval
	cb    xval
	fname string
	mem   map[int64]word
	ntmp  int
	out   []stmt
	sp    int64
	syms  []symbol
	tabs  map[string]string
	v     [32][4]word
	x     [32]xval
}

const (
	kInt    = 'i'
	kOpaque = 'o'
	kPtr    = 'p'

	wFloat  = 'f'
	wHigh   = 'h'
	wOpaque = 'o'
	wX      = 'x'
	wZero   = 'z'
)

var (
	insnLine  = regexp.MustCompile(`^([0-9a-f]+)\t(\S+)\s*(.*)$`)
	labelLine = regexp.MustCompile(`^[_A-Za-z].*:$`)
	lane      = regexp.MustCompile(`^v(\d+)\[(\d+)\]$`)
	operands  = regexp.MustCompile(`,\s*`)
	pnts      = []string{"cos64", "cos32", "cos16", "cos8", "cos4"}
	scalars   = map[string]bool{"COS6_1": true, "COS6_2": true}
)

func parseListing(listing string, names []string) map[string][]insn {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	out := map[string][]insn{}
	cur := ""
	for _, l := range strings.Split(listing, "\n") {
		if labelLine.MatchString(l) {
			cur = l[:len(l)-1]
			continue
		}
		if !want[cur] {
			continue
		}
		m := insnLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		a, _ := strconv.ParseUint(m[1], 16, 64)
		args, _, _ := strings.Cut(m[3], " ;")
		out[cur] = append(out[cur], insn{addr: a, args: strings.TrimSpace(args), op: m[2], raw: m[3]})
	}
	return out
}

func parseSymbols(nm string) []symbol {
	var syms []symbol
	for _, l := range strings.Split(nm, "\n") {
		f := strings.Fields(l)
		if len(f) != 3 {
			continue
		}
		a, err := strconv.ParseUint(f[0], 16, 64)
		if err != nil {
			continue
		}
		syms = append(syms, symbol{addr: a, name: f[2]})
	}
	sort.SliceStable(syms, func(i, j int) bool { return syms[i].addr < syms[j].addr })
	return syms
}

func splitOperands(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range s {
		switch c {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if strings.TrimSpace(s[start:]) != "" {
		out = append(out, strings.TrimSpace(s[start:]))
	}
	return out
}

func imm(s string) int64 {
	v, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(s), "#"), 0, 64)
	if err != nil {
		panic(errors.Newf("bad immediate %q", s))
	}
	return v
}

func regNum(r string) int {
	n, err := strconv.Atoi(r[1:])
	if err != nil {
		panic(errors.Newf("bad register %q", r))
	}
	return n
}

func (m *machine) fail(format string, args ...any) {
	panic(errors.Newf("%s: "+format, append([]any{m.fname}, args...)...))
}

func (m *machine) tmp(expr string) string {
	m.ntmp++
	t := fmt.Sprintf("t%d", m.ntmp)
	m.out = append(m.out, stmt{def: true, expr: expr, name: t})
	return t
}

func (m *machine) lane(r, l int) string {
	switch w := m.v[r][l]; w.kind {
	case wZero:
		return "0"
	case wFloat:
		return w.expr
	}
	m.fail("opaque lane V%d.%d used as float", r, l)
	return ""
}

func (m *machine) symAddr(a uint64) (string, int64) {
	var best *symbol
	for i := range m.syms {
		if m.syms[i].addr > a {
			break
		}
		best = &m.syms[i]
	}
	if best == nil {
		m.fail("no symbol at %#x", a)
	}
	base, _, split := strings.Cut(best.name, ".")
	start := best.addr
	if split {
		for _, s := range m.syms {
			if b, _, _ := strings.Cut(s.name, "."); b == base && s.addr < start {
				start = s.addr
			}
		}
	}
	t, ok := m.tabs[base]
	if !ok {
		m.fail("unmapped symbol %s (+%#x) at %#x", best.name, a-best.addr, a)
	}
	return t, int64(a - start)
}

func (m *machine) namedSym(name string) (string, int64) {
	var at []uint64
	for _, s := range m.syms {
		if s.name == name {
			at = append(at, s.addr)
		}
	}
	if len(at) != 1 {
		m.fail("symbol %s found %d times", name, len(at))
	}
	return m.symAddr(at[0])
}

func (m *machine) xreg(r string) xval {
	switch r {
	case "sp":
		return xval{base: "SP", kind: kPtr, n: m.sp}
	case "xzr", "wzr":
		return xval{kind: kInt}
	}
	x := m.x[regNum(r)]
	if r[0] == 'w' {
		if x.kind != kInt {
			m.fail("w register %s holds %v", r, x)
		}
		return xval{kind: kInt, n: x.n & 0xffffffff}
	}
	return x
}

func (m *machine) setx(r string, v xval) {
	if r == "sp" {
		if v.kind != kPtr || v.base != "SP" {
			m.fail("sp set to %v", v)
		}
		m.sp = v.n
		return
	}
	if r[0] == 'w' {
		if v.kind != kInt {
			m.fail("w register %s set to %v", r, v)
		}
		v.n &= 0xffffffff
	}
	m.x[regNum(r)] = v
}

func (m *machine) operandValue(s string) xval {
	if strings.HasPrefix(s, "#") {
		return xval{kind: kInt, n: imm(s)}
	}
	return m.xreg(s)
}

func add(a, b xval, sign int64) (xval, bool) {
	switch {
	case a.kind == kPtr && b.kind == kInt:
		return xval{base: a.base, kind: kPtr, n: a.n + sign*b.n}, true
	case a.kind == kInt && b.kind == kPtr && sign > 0:
		return xval{base: b.base, kind: kPtr, n: b.n + a.n}, true
	case a.kind == kInt && b.kind == kInt:
		return xval{kind: kInt, n: a.n + sign*b.n}, true
	}
	return xval{}, false
}

type address struct {
	base string
	off  int64
	pre  bool
	reg  string
}

func (m *machine) address(s string) address {
	pre := strings.HasSuffix(s, "!")
	s = strings.TrimSuffix(s, "!")
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		m.fail("bad memory operand %q", s)
	}
	parts := operands.Split(s[1:len(s)-1], -1)
	var off int64
	if len(parts) > 1 {
		off = imm(parts[1])
	}
	b := m.xreg(parts[0])
	if b.kind != kPtr {
		m.fail("%s is not a pointer: %v", parts[0], b)
	}
	return address{base: b.base, off: b.n + off, pre: pre, reg: parts[0]}
}

func (m *machine) writeback(a address, delta int64) {
	b := m.xreg(a.reg)
	b.n += delta
	m.setx(a.reg, b)
}

func (m *machine) read(base string, off int64) word {
	switch {
	case base == "SP":
		if w, ok := m.mem[off]; ok {
			return w
		}
		return word{kind: wOpaque}
	case contains(m.args, base):
		return word{expr: m.tmp(fmt.Sprintf("%s[%d]", base, off/4)), kind: wFloat}
	case scalars[base]:
		if off != 0 {
			m.fail("%s+%d", base, off)
		}
		return word{expr: base, kind: wFloat}
	case base == "pnts":
		m.fail("pnts read as a float")
	}
	if off%4 != 0 {
		m.fail("unaligned %s+%d", base, off)
	}
	return word{expr: fmt.Sprintf("%s[%d]", base, off/4), kind: wFloat}
}

func (m *machine) write(base string, off int64, w word) {
	if base == "SP" {
		m.mem[off] = w
		return
	}
	if !contains(m.args, base) {
		m.fail("store to table %s", base)
	}
	e := "0"
	switch w.kind {
	case wZero:
	case wFloat:
		e = w.expr
	default:
		m.fail("opaque store to %s+%d", base, off)
	}
	m.out = append(m.out, stmt{expr: fmt.Sprintf("%s[%d] = %s", base, off/4, e)})
}

func (m *machine) readX(base string, off int64) xval {
	switch base {
	case "pnts":
		return xval{base: pnts[off/8], kind: kPtr}
	case "rb_fake_guard":
		return xval{base: "guard", kind: kOpaque}
	case "SP":
		if w := m.mem[off]; w.kind == wX {
			return w.x
		}
		return xval{base: "stk", kind: kOpaque}
	}
	m.fail("8-byte load from %s", base)
	return xval{}
}

func (m *machine) writeX(base string, off int64, x xval) {
	if base == "SP" {
		m.mem[off] = word{kind: wX, x: x}
		m.mem[off+4] = word{kind: wHigh}
		return
	}
	if contains(m.args, base) && x == (xval{kind: kInt}) {
		m.write(base, off, word{kind: wZero})
		m.write(base, off+4, word{kind: wZero})
		return
	}
	m.fail("8-byte store %v to %s", x, base)
}

func fpWidth(r string) int {
	switch r[0] {
	case 's':
		return 1
	case 'd':
		return 2
	case 'q':
		return 4
	}
	return 0
}

func (m *machine) loadV(r string, base string, off int64) {
	n, lanes := regNum(r), fpWidth(r)
	for k := range lanes {
		m.v[n][k] = m.read(base, off+int64(4*k))
	}
	for k := lanes; k < 4; k++ {
		m.v[n][k] = word{kind: wZero}
	}
}

func (m *machine) storeV(r string, base string, off int64) {
	n := regNum(r)
	for k := range fpWidth(r) {
		m.write(base, off+int64(4*k), m.v[n][k])
	}
}

func (m *machine) setScalar(r string, expr string) {
	m.v[regNum(r)] = [4]word{{expr: expr, kind: wFloat}, {kind: wZero}, {kind: wZero}, {kind: wZero}}
}

func (m *machine) vreg(r string) int {
	r, _, _ = strings.Cut(r, ".")
	r, _, _ = strings.Cut(r, "[")
	return regNum(r)
}

func binop(op string, a, b string) string {
	if op == "*" {
		return fmt.Sprintf("float32(%s * %s)", a, b)
	}
	return fmt.Sprintf("%s %s %s", a, op, b)
}

var arith = map[string]string{"fadd": "+", "fmul": "*", "fsub": "-"}

func (m *machine) run(insns []insn) {
	index := map[uint64]int{}
	for i, in := range insns {
		index[in.addr] = i
	}
	jump := func(target string) int {
		a, err := strconv.ParseUint(strings.TrimPrefix(target, "0x"), 16, 64)
		if err != nil {
			m.fail("bad branch target %q", target)
		}
		i, ok := index[a]
		if !ok {
			m.fail("branch out of function to %#x", a)
		}
		return i
	}
	for pc, steps := 0, 0; pc < len(insns); steps++ {
		if steps > 1_000_000 {
			m.fail("does not terminate")
		}
		in := insns[pc]
		pc++
		o := splitOperands(in.args)
		switch op := in.op; {
		case op == "nop":
		case op == "ret":
			return
		case op == "bl":
			if !strings.Contains(in.raw, "___stack_chk_fail") {
				m.fail("call %s", in.raw)
			}
		case op == "b":
			pc = jump(o[0])
		case op == "b.ne" || op == "b.eq":
			if (m.ca != m.cb) == (op == "b.ne") {
				pc = jump(o[0])
			}
		case op == "cmp":
			m.ca, m.cb = m.operandValue(o[0]), m.operandValue(o[1])
		case op == "adr":
			t, off := m.symAddr(in.addr + uint64(imm(o[1])))
			m.setx(o[0], xval{base: t, kind: kPtr, n: off})
		case op == "mov" && o[0][0] != 'v':
			m.setx(o[0], m.operandValue(o[1]))
		case op == "add" || op == "sub":
			sign := int64(1)
			if op == "sub" {
				sign = -1
			}
			v, ok := add(m.xreg(o[1]), m.operandValue(o[2]), sign)
			if !ok {
				m.fail("%s %s", op, in.args)
			}
			m.setx(o[0], v)
		case (op == "ldr" || op == "str") && (o[0][0] == 'x' || o[0][0] == 'w'):
			if strings.Contains(in.raw, "literal pool symbol address: ___stack_chk_guard") {
				m.setx(o[0], xval{base: "rb_fake_guard", kind: kPtr})
				break
			}
			if o[0][0] == 'w' {
				m.fail("32-bit integer memory access %s", in.args)
			}
			a := m.address(strings.Join(o[1:], ", "))
			if op == "ldr" {
				m.setx(o[0], m.readX(a.base, a.off))
			} else {
				m.writeX(a.base, a.off, m.xreg(o[0]))
			}
			if a.pre {
				m.writeback(a, a.off-m.xreg(a.reg).n)
			}
		case (op == "ldp" || op == "stp") && (o[0][0] == 'x' || o[0][0] == 'w'):
			a := m.address(o[2])
			if op == "ldp" {
				m.setx(o[0], m.readX(a.base, a.off))
				m.setx(o[1], m.readX(a.base, a.off+8))
			} else {
				m.writeX(a.base, a.off, m.xreg(o[0]))
				m.writeX(a.base, a.off+8, m.xreg(o[1]))
			}
			m.postIndex(a, o)
		case (op == "ldr" || op == "str" || op == "ldur" || op == "stur") && fpWidth(o[0]) > 0:
			if op == "ldr" && !strings.HasPrefix(o[1], "[") {
				t, off := m.namedSym(o[1])
				m.loadV(o[0], t, off)
				break
			}
			if len(o) != 2 {
				m.fail("post-indexed %s %s", op, in.args)
			}
			a := m.address(o[1])
			if op[0] == 'l' {
				m.loadV(o[0], a.base, a.off)
			} else {
				m.storeV(o[0], a.base, a.off)
			}
			if a.pre {
				m.writeback(a, a.off-m.xreg(a.reg).n)
			}
		case (op == "ldp" || op == "stp") && fpWidth(o[0]) > 0:
			a := m.address(o[2])
			n := int64(4 * fpWidth(o[0]))
			if op == "ldp" {
				m.loadV(o[0], a.base, a.off)
				m.loadV(o[1], a.base, a.off+n)
			} else {
				m.storeV(o[0], a.base, a.off)
				m.storeV(o[1], a.base, a.off+n)
			}
			m.postIndex(a, o)
		case op == "fmov" && strings.HasPrefix(o[1], "#") && o[0][0] == 's':
			m.setScalar(o[0], fmt.Sprintf("float32(%s)", o[1][1:]))
		case arith[op] != "" && o[0][0] == 's' && !strings.Contains(in.args, "["):
			m.setScalar(o[0], m.tmp(binop(arith[op], m.lane(regNum(o[1]), 0), m.lane(regNum(o[2]), 0))))
		case op == "fmul.s" && o[0][0] == 's':
			l := lane.FindStringSubmatch(o[2])
			r, _ := strconv.Atoi(l[1])
			k, _ := strconv.Atoi(l[2])
			m.setScalar(o[0], m.tmp(binop("*", m.lane(regNum(o[1]), 0), m.lane(r, k))))
		case strings.HasPrefix(op, "fm") || strings.HasPrefix(op, "fnm"):
			if o[0][0] != 's' {
				m.fail("unsupported %s %s", op, in.args)
			}
			n, mm, a := m.lane(regNum(o[1]), 0), m.lane(regNum(o[2]), 0), m.lane(regNum(o[3]), 0)
			var e string
			switch op {
			case "fmadd":
				e = fmt.Sprintf("fp.FMA32(%s, %s, %s)", n, mm, a)
			case "fmsub":
				e = fmt.Sprintf("fp.FMA32(-%s, %s, %s)", n, mm, a)
			case "fnmadd":
				e = fmt.Sprintf("fp.FMA32(-%s, %s, -%s)", n, mm, a)
			case "fnmsub":
				e = fmt.Sprintf("fp.FMA32(%s, %s, -%s)", n, mm, a)
			default:
				m.fail("unsupported %s %s", op, in.args)
			}
			m.setScalar(o[0], m.tmp(e))
		case op == "fadd.4s" || op == "fsub.4s" || op == "fmul.4s" || op == "fadd.2s" || op == "fsub.2s" || op == "fmul.2s":
			sym, lanes := arith[op[:4]], int(op[len(op)-2]-'0')
			d, n := m.vreg(o[0]), m.vreg(o[1])
			var res [4]word
			for i := range res {
				res[i] = word{kind: wZero}
			}
			for i := range lanes {
				b := ""
				if l := lane.FindStringSubmatch(o[2]); l != nil {
					r, _ := strconv.Atoi(l[1])
					k, _ := strconv.Atoi(l[2])
					b = m.lane(r, k)
				} else {
					b = m.lane(m.vreg(o[2]), i)
				}
				res[i] = word{expr: m.tmp(binop(sym, m.lane(n, i), b)), kind: wFloat}
			}
			m.v[d] = res
		case op == "rev64.4s":
			s := m.v[m.vreg(o[1])]
			m.v[m.vreg(o[0])] = [4]word{s[1], s[0], s[3], s[2]}
		case op == "ext.16b":
			k := imm(o[3])
			if k%4 != 0 {
				m.fail("ext by %d bytes", k)
			}
			w := append(append([]word{}, m.v[m.vreg(o[1])][:]...), m.v[m.vreg(o[2])][:]...)
			m.v[m.vreg(o[0])] = [4]word(w[k/4 : k/4+4])
		default:
			m.fail("unsupported: %x %s %s", in.addr, op, in.args)
		}
	}
}

func (m *machine) postIndex(a address, o []string) {
	if len(o) == 4 {
		m.writeback(a, imm(o[3]))
	} else if a.pre {
		m.writeback(a, a.off-m.xreg(a.reg).n)
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

var tempName = regexp.MustCompile(`\bt\d+\b`)

func prune(out []stmt) []stmt {
	for {
		used := map[string]bool{}
		for _, s := range out {
			for _, t := range tempName.FindAllString(s.expr, -1) {
				used[t] = true
			}
		}
		var next []stmt
		for _, s := range out {
			if !s.def || used[s.name] {
				next = append(next, s)
			}
		}
		if len(next) == len(out) {
			return out
		}
		out = next
	}
}

func translate(f function, syms []symbol, tabs map[string]string) (code string, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	m := &machine{args: f.args, fname: f.name, mem: map[int64]word{}, syms: syms, tabs: tabs}
	for i := range m.v {
		for k := range m.v[i] {
			m.v[i][k] = word{kind: wZero}
		}
	}
	for i := range m.x {
		m.x[i] = xval{kind: kInt}
	}
	for i, a := range f.args {
		m.x[i] = xval{base: a, kind: kPtr}
	}
	m.run(f.insns)
	out := prune(m.out)
	hi := map[string]int{}
	index := regexp.MustCompile(`\b(` + strings.Join(f.args, "|") + `)\[(\d+)\]`)
	for _, s := range out {
		text := s.expr
		for _, g := range index.FindAllStringSubmatch(text, -1) {
			i, _ := strconv.Atoi(g[2])
			if _, ok := hi[g[1]]; !ok || i > hi[g[1]] {
				hi[g[1]] = i
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s {\n", f.sig)
	for _, a := range f.args {
		if i, ok := hi[a]; ok {
			fmt.Fprintf(&b, "\t_ = %s[%d]\n", a, i)
		}
	}
	for _, s := range out {
		switch {
		case s.def && strings.HasPrefix(s.expr, "fp.FMA32("):
			fmt.Fprintf(&b, "\t%s, ok := fp.FMA32Try(%s\n", s.name, strings.TrimPrefix(s.expr, "fp.FMA32("))
			fmt.Fprintf(&b, "\tif !ok {\n\t\t%s = %s\n\t}\n", s.name, s.expr)
		case s.def:
			fmt.Fprintf(&b, "\t%s := %s\n", s.name, s.expr)
		default:
			fmt.Fprintf(&b, "\t%s\n", s.expr)
		}
	}
	b.WriteString("}\n")
	return b.String(), nil
}
