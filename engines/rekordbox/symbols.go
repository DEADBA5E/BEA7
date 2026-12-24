package rekordbox

import (
	"bytes"
	"debug/macho"
	"fmt"
	"slices"
	"strings"

	"github.com/cockroachdb/errors"
)

func symbolHeader(lib, names []byte) ([]byte, error) {
	f, err := macho.NewFile(bytes.NewReader(lib))
	if err != nil {
		return nil, errors.Wrap(err, "rekordbox: read symbols")
	}
	defer f.Close()
	addrs := map[string][]uint64{}
	for line := range strings.Lines(string(names)) {
		_, symbol, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			return nil, errors.Newf("rekordbox: symbol line %q, want a name and a symbol", line)
		}
		addrs[symbol] = nil
	}
	if f.Symtab != nil {
		for _, s := range f.Symtab.Syms {
			if at, ok := addrs[s.Name]; ok && s.Sect != 0 && !slices.Contains(at, s.Value) {
				addrs[s.Name] = append(at, s.Value)
			}
		}
	}
	var out bytes.Buffer
	var missing []string
	for line := range strings.Lines(string(names)) {
		name, symbol, _ := strings.Cut(strings.TrimSpace(line), " ")
		at := addrs[symbol]
		if len(at) != 1 {
			missing = append(missing, fmt.Sprintf("%s (%d matches)", name, len(at)))
			continue
		}
		fmt.Fprintf(&out, "#define RB_%s 0x%xULL\n", name, at[0])
	}
	if len(missing) > 0 {
		return nil, errors.Mark(errors.Newf("rekordbox: the app's symbol table does not name %s", strings.Join(missing, ", ")), ErrVersion)
	}
	return out.Bytes(), nil
}
