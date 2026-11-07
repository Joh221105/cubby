package manifest

import (
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

// position is a 1-based line and column in the manifest source.
type position struct {
	line, column int
}

// positionIndex maps dotted key paths such as "launch.ready.http" to where the
// key first appears in the source. Decoding into a map loses positions, so the
// validator uses this index to point each diagnostic at the right line.
type positionIndex map[string]position

// indexPositions walks the TOML syntax tree of data, which must already have
// parsed without errors.
func indexPositions(data []byte) positionIndex {
	idx := positionIndex{}
	var p unstable.Parser
	p.Reset(data)
	var table []string
	for p.NextExpression() {
		expr := p.Expression()
		switch expr.Kind {
		case unstable.Table, unstable.ArrayTable:
			table = idx.addKey(&p, nil, expr.Key())
		case unstable.KeyValue:
			idx.addKeyValue(&p, table, expr)
		}
	}
	return idx
}

func (idx positionIndex) addKeyValue(p *unstable.Parser, prefix []string, kv *unstable.Node) {
	path := idx.addKey(p, prefix, kv.Key())
	if value := kv.Value(); value.Kind == unstable.InlineTable {
		children := value.Children()
		for children.Next() {
			idx.addKeyValue(p, path, children.Node())
		}
	}
}

// addKey records each part of a possibly dotted key and returns the full path.
func (idx positionIndex) addKey(p *unstable.Parser, prefix []string, key unstable.Iterator) []string {
	path := slices.Clone(prefix)
	for key.Next() {
		node := key.Node()
		path = append(path, string(node.Data))
		name := strings.Join(path, ".")
		if _, seen := idx[name]; !seen {
			start := p.Shape(node.Raw).Start
			idx[name] = position{start.Line, start.Column}
		}
	}
	return path
}

// lookup returns the position of path, or of its nearest parent that appears
// in the source. A key that is missing entirely is reported at its table, and
// a missing table at line 0 (the whole file).
func (idx positionIndex) lookup(path string) position {
	for path != "" {
		if pos, ok := idx[path]; ok {
			return pos
		}
		cut := strings.LastIndexByte(path, '.')
		if cut < 0 {
			break
		}
		path = path[:cut]
	}
	return position{}
}
