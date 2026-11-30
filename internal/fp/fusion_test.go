package fp

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	asmPosition = regexp.MustCompile(`\(([^():]+\.go):(\d+)\)`)
	fusedOp     = regexp.MustCompile(`\t(F(N)?M(ADD|SUB)[DS]|VFM(L[AS])|VFN?M(ADD|SUB)(132|213|231)?[SP][SD]|FMLA|FMLS)\t`)
)

type fusionReport struct {
	explicit   int
	violations []string
}

func goOutput(t *testing.T, dir string, env []string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out.String())
	}
	return out.Bytes()
}

func moduleRoot(t *testing.T) (dir, path string) {
	t.Helper()
	f := strings.Fields(string(goOutput(t, ".", nil, "list", "-m", "-f", "{{.Dir}} {{.Path}}")))
	if len(f) != 2 {
		t.Fatalf("go list -m: %q", f)
	}
	return f[0], f[1]
}

func scanFusion(asm []byte, root, module string) fusionReport {
	fpDir := filepath.Join(root, "internal", "fp") + string(filepath.Separator)
	lines := map[string][]string{}
	source := func(file string, n int) string {
		if _, ok := lines[file]; !ok {
			b, _ := os.ReadFile(file)
			lines[file] = strings.Split(string(b), "\n")
		}
		if l := lines[file]; n >= 1 && n <= len(l) {
			return l[n-1]
		}
		return ""
	}
	var r fusionReport
	sc := bufio.NewScanner(bytes.NewReader(asm))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		text := sc.Text()
		if !fusedOp.MatchString(text) {
			continue
		}
		m := asmPosition.FindStringSubmatch(text)
		if m == nil {
			r.violations = append(r.violations, "fused op without position: "+strings.TrimSpace(text))
			continue
		}
		file := m[1]
		if rel, ok := strings.CutPrefix(file, module+"/"); ok {
			file = filepath.Join(root, rel)
		}
		n, _ := strconv.Atoi(m[2])
		if strings.HasPrefix(file, fpDir) && strings.Contains(source(file, n), "math.FMA(") {
			r.explicit++
			continue
		}
		r.violations = append(r.violations, m[1]+":"+m[2]+": "+strings.TrimSpace(text))
	}
	return r
}

func TestNoImplicitFusion(t *testing.T) {
	t.Run("assembly", func(t *testing.T) {
		if testing.Short() {
			t.Skip("compiles the module for linux/arm64 and linux/amd64")
		}
		root, module := moduleRoot(t)
		for _, tc := range []struct {
			env  []string
			name string
		}{
			{[]string{"GOOS=linux", "GOARCH=amd64", "GOAMD64=v3", "CGO_ENABLED=0"}, "linux-amd64-v3"},
			{[]string{"GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0"}, "linux-arm64"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				asm := goOutput(t, root, tc.env, "build", "-gcflags="+module+"/...=-S", "./...")
				r := scanFusion(asm, root, module)
				for _, v := range r.violations {
					t.Errorf("implicit fusion: %s", v)
				}
				if r.explicit == 0 {
					t.Error("no explicit math.FMA sites found in the assembly")
				}
				t.Logf("%d explicit FMA sites", r.explicit)
			})
		}
	})
}
