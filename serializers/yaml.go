package serializers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/oliverhaas/djangogo/internal/pyjson"
	"github.com/oliverhaas/djangogo/orm"
)

// YAMLFormat implements Format for Django's "yaml" serializer, porting
// django.core.serializers.pyyaml.
type YAMLFormat struct{}

// Serialize writes objs to w as a YAML block sequence of mappings, matching
// the output of Django's serializer with PyYAML's safe dumper: keys in field
// order, plain scalars where a YAML 1.1 reader gives them back unchanged and
// single quotes otherwise, and sequences inside mappings without extra
// indentation.
//
// Options.Indent between 2 and 9 sets the indentation of nested mappings; any
// other value selects 2, as PyYAML does. Two differences to PyYAML remain:
// long scalars are not folded at 80 columns, and with an indentation other
// than 2 the mapping of each object starts two columns in, after "- ", where
// PyYAML aligns it with the indentation.
func (YAMLFormat) Serialize(w io.Writer, objs iter.Seq2[*Object, error], o *Options) error {
	if o == nil {
		o = NewOptions()
	}
	root := &yaml.Node{Kind: yaml.SequenceNode}
	for obj, err := range objs {
		if err != nil {
			return err
		}
		node, err := yamlObjectNode(obj)
		if err != nil {
			return err
		}
		root.Content = append(root.Content, node)
	}
	indent := 2
	if o.Indent > 1 && o.Indent < 10 {
		indent = o.Indent
	}
	enc := yaml.NewEncoder(w)
	enc.SetIndent(indent)
	// PyYAML writes the items of a sequence that is the value of a mapping
	// key at the indentation of the key.
	enc.CompactSeqIndent()
	if err := enc.Encode(root); err != nil {
		return &SerializationError{Err: err}
	}
	if err := enc.Close(); err != nil {
		return &SerializationError{Err: err}
	}
	return nil
}

// yamlObjectNode builds the mapping of one serialized object with the keys
// model, pk when the object has one, and fields.
func yamlObjectNode(obj *Object) (*yaml.Node, error) {
	fields := &yaml.Node{Kind: yaml.MappingNode}
	for _, fv := range obj.Fields {
		value, err := yamlValueNode(fv.Value)
		if err != nil {
			return nil, err
		}
		fields.Content = append(fields.Content, yamlStringNode(fv.Name), value)
	}
	out := &yaml.Node{Kind: yaml.MappingNode}
	out.Content = append(out.Content, yamlStringNode("model"), yamlStringNode(obj.Model))
	if obj.HasPK {
		pk, err := yamlValueNode(obj.PK)
		if err != nil {
			return nil, err
		}
		out.Content = append(out.Content, yamlStringNode("pk"), pk)
	}
	out.Content = append(out.Content, yamlStringNode("fields"), fields)
	return out, nil
}

// yamlPlainNode returns a plain scalar without a tag, for values whose text a
// YAML reader resolves to their type.
func yamlPlainNode(text string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: text}
}

// yamlStringNode returns the scalar of a string. The scalar is plain unless a
// YAML reader would resolve the plain text to another type, such as "10:00:00"
// (a sexagesimal integer in YAML 1.1) or "yes", or the string spans lines;
// then it is single-quoted, as PyYAML's emitter chooses. The emitter itself
// falls back to quotes for strings that cannot be plain at all.
func yamlStringNode(s string) *yaml.Node {
	n := yamlPlainNode(s)
	if pyYAMLResolve(s) != "str" || n.ShortTag() != "!!str" || strings.ContainsAny(s, "\n\r\u0085\u2028\u2029") {
		n.Style = yaml.SingleQuotedStyle
	}
	return n
}

// yamlValueNode converts a field value of an Object into a YAML node, as
// PyYAML's SafeRepresenter with Django's representers for Decimal and
// ordered mappings.
func yamlValueNode(v any) (*yaml.Node, error) {
	switch x := v.(type) {
	case nil:
		return yamlPlainNode("null"), nil
	case bool:
		return yamlPlainNode(strconv.FormatBool(x)), nil
	case string:
		return yamlStringNode(x), nil
	case int64:
		return yamlPlainNode(strconv.FormatInt(x, 10)), nil
	case int:
		return yamlPlainNode(strconv.Itoa(x)), nil
	case float64:
		return yamlPlainNode(yamlFloat(x)), nil
	case float32:
		return yamlPlainNode(yamlFloat(float64(x))), nil
	case json.Number:
		return yamlNumberNode(x), nil
	case time.Time:
		return yamlPlainNode(formatYAMLDateTime(x)), nil
	case orm.Date:
		return yamlPlainNode(x.String()), nil
	case orm.Time:
		// Django writes a time as its string because YAML has no time type.
		return yamlStringNode(x.String()), nil
	case orm.Decimal:
		return yamlStringNode(x.String()), nil
	case orm.UUID:
		return yamlStringNode(x.String()), nil
	case pyjson.Object:
		out := &yaml.Node{Kind: yaml.MappingNode}
		for _, m := range x {
			value, err := yamlValueNode(m.Value)
			if err != nil {
				return nil, err
			}
			out.Content = append(out.Content, yamlStringNode(m.Key), value)
		}
		return out, nil
	case []any:
		out := &yaml.Node{Kind: yaml.SequenceNode}
		for _, item := range x {
			value, err := yamlValueNode(item)
			if err != nil {
				return nil, err
			}
			out.Content = append(out.Content, value)
		}
		return out, nil
	}
	return yamlReflectNode(v)
}

// yamlReflectNode converts the values yamlValueNode does not name: named
// numbers, strings and booleans, slices and arrays, and maps with string
// keys, which are written in key order.
func yamlReflectNode(v any) (*yaml.Node, error) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Bool:
		return yamlPlainNode(strconv.FormatBool(rv.Bool())), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return yamlPlainNode(strconv.FormatInt(rv.Int(), 10)), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return yamlPlainNode(strconv.FormatUint(rv.Uint(), 10)), nil
	case reflect.Float32, reflect.Float64:
		return yamlPlainNode(yamlFloat(rv.Float())), nil
	case reflect.String:
		return yamlStringNode(rv.String()), nil
	case reflect.Slice, reflect.Array:
		out := &yaml.Node{Kind: yaml.SequenceNode}
		for i := range rv.Len() {
			value, err := yamlValueNode(rv.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			out.Content = append(out.Content, value)
		}
		return out, nil
	case reflect.Map:
		if rv.Type().Key().Kind() == reflect.String {
			keys := rv.MapKeys()
			slices.SortFunc(keys, func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) })
			out := &yaml.Node{Kind: yaml.MappingNode}
			for _, k := range keys {
				value, err := yamlValueNode(rv.MapIndex(k).Interface())
				if err != nil {
					return nil, err
				}
				out.Content = append(out.Content, yamlStringNode(k.String()), value)
			}
			return out, nil
		}
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return yamlPlainNode("null"), nil
		}
		return yamlValueNode(rv.Elem().Interface())
	}
	return nil, &SerializationError{Message: fmt.Sprintf("cannot represent an object: %v", v)}
}

// yamlNumberNode writes a number of a decoded JSON value: an integer as it
// is, anything else as the float Python's json module reads.
func yamlNumberNode(n json.Number) *yaml.Node {
	s := string(n)
	if !strings.ContainsAny(s, ".eE") {
		return yamlPlainNode(s)
	}
	f, _ := strconv.ParseFloat(s, 64)
	return yamlPlainNode(yamlFloat(f))
}

// yamlFloat formats f as PyYAML's represent_float: Python's repr in lower
// case, with ".0" added before the exponent of a repr without a dot, and
// .inf, -.inf and .nan for the special values.
func yamlFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return ".nan"
	case math.IsInf(f, 1):
		return ".inf"
	case math.IsInf(f, -1):
		return "-.inf"
	}
	s := strings.ToLower(pyjson.FormatFloat(f))
	if !strings.Contains(s, ".") && strings.Contains(s, "e") {
		s = strings.Replace(s, "e", ".0e", 1)
	}
	return s
}

// formatYAMLDateTime formats t as Python's datetime.isoformat(" "), which
// PyYAML writes for a datetime: "YYYY-MM-DD HH:MM:SS[.ffffff]+HH:MM". A
// time.Time always has an offset, so the text always ends with it.
func formatYAMLDateTime(t time.Time) string {
	base := fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d",
		t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second())
	if micro := t.Nanosecond() / 1000; micro != 0 {
		base += fmt.Sprintf(".%06d", micro)
	}
	return base + t.Format("-07:00")
}

// The implicit resolvers of PyYAML's SafeLoader, the types of YAML 1.1.
var (
	pyYAMLBoolRE  = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	pyYAMLFloatRE = regexp.MustCompile(`^(?:[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+][0-9]+)?` +
		`|\.[0-9][0-9_]*(?:[eE][-+][0-9]+)?` +
		`|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*` +
		`|[-+]?\.(?:inf|Inf|INF)` +
		`|\.(?:nan|NaN|NAN))$`)
	pyYAMLIntRE = regexp.MustCompile(`^(?:[-+]?0b[0-1_]+` +
		`|[-+]?0[0-7_]+` +
		`|[-+]?(?:0|[1-9][0-9_]*)` +
		`|[-+]?0x[0-9a-fA-F_]+` +
		`|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	pyYAMLNullRE      = regexp.MustCompile(`^(?:~|null|Null|NULL|)$`)
	pyYAMLTimestampRE = regexp.MustCompile(`^(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]` +
		`|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?` +
		`(?:[Tt]|[ \t]+)[0-9][0-9]?` +
		`:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?` +
		`(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)$`)
	// pyYAMLTimestampPartsRE is PyYAML's timestamp_regexp, which splits a
	// timestamp into its parts.
	pyYAMLTimestampPartsRE = regexp.MustCompile(`^([0-9][0-9][0-9][0-9])-([0-9][0-9]?)-([0-9][0-9]?)` +
		`(?:(?:[Tt]|[ \t]+)([0-9][0-9]?):([0-9][0-9]):([0-9][0-9])(?:\.([0-9]*))?` +
		`(?:[ \t]*(Z|([-+])([0-9][0-9]?)(?::([0-9][0-9]))?))?)?$`)
)

// pyYAMLResolve returns the type PyYAML's SafeLoader gives the plain scalar
// s: bool, float, int, merge, null, timestamp, value or str. The resolvers
// are tried in PyYAML's order.
func pyYAMLResolve(s string) string {
	switch {
	case pyYAMLBoolRE.MatchString(s):
		return "bool"
	case pyYAMLFloatRE.MatchString(s):
		return "float"
	case pyYAMLIntRE.MatchString(s):
		return "int"
	case s == "<<":
		return "merge"
	case pyYAMLNullRE.MatchString(s):
		return "null"
	case pyYAMLTimestampRE.MatchString(s):
		return "timestamp"
	case s == "=":
		return "value"
	}
	return "str"
}

// Deserialize reads a YAML document holding a sequence of serialized objects
// from r and yields each *Object. Scalars resolve as in PyYAML's SafeLoader,
// with the types of YAML 1.1; a timestamp stays text for the field to parse.
// A YAML error, or a tag the loader does not know, yields a
// DeserializationError with an empty message, as Django raises it for any
// error of yaml.load.
func (YAMLFormat) Deserialize(r io.Reader, _ *Options) iter.Seq2[*Object, error] {
	return func(yield func(*Object, error) bool) {
		if r == nil {
			yield(nil, NewDeserializationError(""))
			return
		}
		data, err := io.ReadAll(r)
		if err != nil {
			yield(nil, &DeserializationError{Err: err})
			return
		}
		decoded, err := loadYAML(data)
		if err != nil {
			yield(nil, &DeserializationError{Err: err})
			return
		}
		if decoded == nil {
			return
		}
		list, ok := decoded.([]any)
		if !ok {
			yield(nil, NewDeserializationError("Error deserializing object: expected a list of objects"))
			return
		}
		for _, item := range list {
			obj, err := objectFromJSON(item)
			if err != nil {
				yield(nil, err)
				return
			}
			if !yield(obj, nil) {
				return
			}
		}
	}
}

// errYAMLAliasing reports a document whose aliases expand to far more nodes
// than it holds, such as a "billion laughs" document or an alias to one of
// its own ancestors.
var errYAMLAliasing = errors.New("yaml: document contains excessive aliasing")

// loadYAML reads the single document of data into nil, pyjson.Object, []any
// and scalar values, as yaml.safe_load. An empty stream gives nil.
func loadYAML(data []byte) (any, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("expected a single document in the stream")
	}
	// Aliases are expanded, so the budget bounds the work for documents
	// whose aliases nest or point back at an ancestor.
	budget := 4*len(data) + 10000
	return yamlLoadNode(&doc, &budget)
}

// yamlLoadNode converts a node and its content, spending one unit of budget
// for each node.
func yamlLoadNode(n *yaml.Node, budget *int) (any, error) {
	*budget--
	if *budget < 0 {
		return nil, errYAMLAliasing
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return yamlLoadNode(n.Content[0], budget)
	case yaml.AliasNode:
		return yamlLoadNode(n.Alias, budget)
	case yaml.SequenceNode:
		if err := yamlCheckCollectionTag(n, "!!seq"); err != nil {
			return nil, err
		}
		out := make([]any, 0, len(n.Content))
		for _, item := range n.Content {
			v, err := yamlLoadNode(item, budget)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		if err := yamlCheckCollectionTag(n, "!!map"); err != nil {
			return nil, err
		}
		return yamlLoadMapping(n, budget)
	case yaml.ScalarNode:
		return yamlLoadScalar(n)
	}
	return nil, fmt.Errorf("yaml: unknown node kind %d", n.Kind)
}

// yamlCheckCollectionTag rejects an explicit tag on a collection other than
// its standard one, as SafeLoader has no constructor for it.
func yamlCheckCollectionTag(n *yaml.Node, std string) error {
	if n.Style&yaml.TaggedStyle != 0 && n.Tag != std {
		return fmt.Errorf("could not determine a constructor for the tag %q", n.Tag)
	}
	return nil
}

// yamlPair is one key and value of a mapping node.
type yamlPair struct {
	key, value *yaml.Node
}

// yamlLoadMapping converts a mapping into a pyjson.Object. Merge keys ("<<")
// are applied first, as PyYAML's flatten_mapping, and a later key replaces
// the value of an earlier one in its place, as a Python dict does. Keys that
// are not strings become their text, as Python's json module writes them.
func yamlLoadMapping(n *yaml.Node, budget *int) (pyjson.Object, error) {
	pairs, err := yamlFlattenMapping(n, budget)
	if err != nil {
		return nil, err
	}
	out := make(pyjson.Object, 0, len(pairs))
	index := make(map[string]int, len(pairs))
	for _, p := range pairs {
		key, err := yamlMappingKey(p.key, budget)
		if err != nil {
			return nil, err
		}
		value, err := yamlLoadNode(p.value, budget)
		if err != nil {
			return nil, err
		}
		if i, ok := index[key]; ok {
			out[i].Value = value
			continue
		}
		index[key] = len(out)
		out = append(out, pyjson.Member{Key: key, Value: value})
	}
	return out, nil
}

// yamlFlattenMapping returns the pairs of a mapping with the pairs of its
// merge keys in front, ports of PyYAML's SafeConstructor.flatten_mapping.
func yamlFlattenMapping(n *yaml.Node, budget *int) ([]yamlPair, error) {
	var merge, own []yamlPair
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		if !yamlIsMergeKey(key) {
			own = append(own, yamlPair{key, value})
			continue
		}
		*budget--
		if *budget < 0 {
			return nil, errYAMLAliasing
		}
		value = yamlDealias(value)
		switch value.Kind {
		case yaml.MappingNode:
			sub, err := yamlFlattenMapping(value, budget)
			if err != nil {
				return nil, err
			}
			merge = append(merge, sub...)
		case yaml.SequenceNode:
			var subs [][]yamlPair
			for _, item := range value.Content {
				item = yamlDealias(item)
				if item.Kind != yaml.MappingNode {
					return nil, errors.New("expected a mapping for merging")
				}
				sub, err := yamlFlattenMapping(item, budget)
				if err != nil {
					return nil, err
				}
				subs = append(subs, sub)
			}
			for i := len(subs) - 1; i >= 0; i-- {
				merge = append(merge, subs[i]...)
			}
		default:
			return nil, errors.New("expected a mapping or list of mappings for merging")
		}
	}
	return append(merge, own...), nil
}

// yamlDealias returns the node an alias points to.
func yamlDealias(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// yamlIsMergeKey reports whether a key node is the merge key "<<".
func yamlIsMergeKey(n *yaml.Node) bool {
	if n.Kind != yaml.ScalarNode {
		return false
	}
	if n.Style&yaml.TaggedStyle != 0 {
		return n.Tag == "!!merge"
	}
	return n.Style == 0 && n.Value == "<<"
}

// yamlMappingKey returns the text of a mapping key. A plain "=" is the
// string "=", as flatten_mapping retags the value key.
func yamlMappingKey(n *yaml.Node, budget *int) (string, error) {
	n = yamlDealias(n)
	if n.Kind != yaml.ScalarNode {
		return "", errors.New("found unhashable key")
	}
	if n.Style == 0 && n.Value == "=" {
		return "=", nil
	}
	v, err := yamlLoadNode(n, budget)
	if err != nil {
		return "", err
	}
	switch x := v.(type) {
	case string:
		return x, nil
	case nil:
		return "null", nil
	case bool:
		return strconv.FormatBool(x), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case float64:
		return pyjson.FormatFloat(x), nil
	case json.Number:
		return string(x), nil
	}
	return n.Value, nil
}

// yamlLoadScalar converts a scalar: a quoted or block scalar is a string, an
// explicit tag selects its constructor, and a plain scalar resolves as in
// pyYAMLResolve.
func yamlLoadScalar(n *yaml.Node) (any, error) {
	var tag string
	switch {
	case n.Style&yaml.TaggedStyle != 0:
		tag = strings.TrimPrefix(n.Tag, "!!")
		if tag == n.Tag {
			return nil, fmt.Errorf("could not determine a constructor for the tag %q", n.Tag)
		}
	case n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return n.Value, nil
	default:
		tag = pyYAMLResolve(n.Value)
	}
	switch tag {
	case "str":
		return n.Value, nil
	case "null":
		return nil, nil
	case "bool":
		switch strings.ToLower(n.Value) {
		case "yes", "true", "on":
			return true, nil
		case "no", "false", "off":
			return false, nil
		}
	case "int":
		if v, ok := pyYAMLInt(n.Value); ok {
			return v, nil
		}
	case "float":
		if v, ok := pyYAMLFloat(n.Value); ok {
			return v, nil
		}
	case "timestamp":
		if v, ok := pyYAMLTimestamp(n.Value); ok {
			return v, nil
		}
	case "binary":
		// A binary field reads base64 text, so the data stays encoded.
		return strings.Join(strings.Fields(n.Value), ""), nil
	default:
		return nil, fmt.Errorf("could not determine a constructor for the tag %q", n.Tag)
	}
	return nil, fmt.Errorf("invalid %s value %q", tag, n.Value)
}

// pyYAMLInt reads a YAML 1.1 integer as construct_yaml_int: underscores are
// ignored, and 0b, 0x, a leading 0 (octal) and colons (base 60) select the
// base. An integer beyond int64 stays a json.Number for the field to reject.
func pyYAMLInt(s string) (any, bool) {
	value := strings.ReplaceAll(s, "_", "")
	neg := strings.HasPrefix(value, "-")
	value = strings.TrimLeft(value, "+-")
	n := new(big.Int)
	var ok bool
	switch {
	case value == "":
		return nil, false
	case value == "0":
		ok = true
	case strings.HasPrefix(value, "0b"):
		_, ok = n.SetString(value[2:], 2)
	case strings.HasPrefix(value, "0x"):
		_, ok = n.SetString(value[2:], 16)
	case value[0] == '0':
		_, ok = n.SetString(value, 8)
	case strings.Contains(value, ":"):
		ok = true
		for part := range strings.SplitSeq(value, ":") {
			d, err := strconv.ParseInt(part, 10, 64)
			if err != nil {
				return nil, false
			}
			n.Mul(n, big.NewInt(60))
			n.Add(n, big.NewInt(d))
		}
	default:
		_, ok = n.SetString(value, 10)
	}
	if !ok {
		return nil, false
	}
	if neg {
		n.Neg(n)
	}
	if n.IsInt64() {
		return n.Int64(), true
	}
	return json.Number(n.String()), true
}

// pyYAMLFloat reads a YAML 1.1 float as construct_yaml_float, including
// .inf, .nan and base 60.
func pyYAMLFloat(s string) (float64, bool) {
	value := strings.ToLower(strings.ReplaceAll(s, "_", ""))
	sign := 1.0
	if strings.HasPrefix(value, "-") {
		sign = -1
	}
	value = strings.TrimLeft(value, "+-")
	switch {
	case value == ".inf":
		return sign * math.Inf(1), true
	case value == ".nan":
		return math.NaN(), true
	case strings.Contains(value, ":"):
		total := 0.0
		for part := range strings.SplitSeq(value, ":") {
			d, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return 0, false
			}
			total = total*60 + d
		}
		return sign * total, true
	}
	f, err := strconv.ParseFloat(value, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return sign * f, true
}

// pyYAMLTimestamp rewrites a YAML 1.1 timestamp as the text Python gives
// the date or datetime PyYAML constructs: "YYYY-MM-DD" for a date, and
// "YYYY-MM-DD HH:MM:SS[.ffffff][+HH:MM]" for a datetime, with "Z" as
// "+00:00". The field then parses the text.
func pyYAMLTimestamp(s string) (string, bool) {
	m := pyYAMLTimestampPartsRE.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	date := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
	if m[4] == "" {
		return date, true
	}
	hour, _ := strconv.Atoi(m[4])
	out := fmt.Sprintf("%s %02d:%s:%s", date, hour, m[5], m[6])
	if fraction := m[7]; fraction != "" {
		out += "." + (fraction + "000000")[:6]
	}
	switch m[8] {
	case "":
	case "Z":
		out += "+00:00"
	default:
		tzHour, _ := strconv.Atoi(m[10])
		tzMinute := "00"
		if m[11] != "" {
			tzMinute = m[11]
		}
		out += fmt.Sprintf("%s%02d:%s", m[9], tzHour, tzMinute)
	}
	return out, true
}
