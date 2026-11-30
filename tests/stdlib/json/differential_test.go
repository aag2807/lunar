package jsontest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"lunar/internal/testutil"
)

const differentialDocs = 10000

// Lua's decode then encode agrees with Go's encoding/json on 10,000 seeded
// random documents: both are written out by one canonical writer, numbers
// normalized (integers within 2^53 exactly, the rest as floats), so only a
// difference in what the text means can show.
func TestDifferentialAgainstGo(t *testing.T) {
	rng := rand.New(rand.NewSource(20261130))
	docs := make([]string, differentialDocs)
	for i := range docs {
		var b strings.Builder
		genValue(rng, &b, 0)
		docs[i] = b.String()
	}
	input := filepath.Join(t.TempDir(), "docs.bin")
	os.WriteFile(input, []byte(strings.Join(docs, "\x00")), 0o644)

	for _, lua := range testutil.Interpreters(t) {
		out, errOut, err := lua.Run(runtimeDir(t, lua.Target), filepath.Join("lib", "differential.lua"), input)
		if err != nil || errOut != "" {
			t.Fatalf("%s: %v %s", lua.Version, err, errOut)
		}
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(lines) != len(docs) {
			t.Fatalf("%s: %d results for %d documents", lua.Version, len(lines), len(docs))
		}
		mismatches := 0
		for i, doc := range docs {
			want, err := canonical(doc)
			if err != nil {
				t.Fatalf("Go refuses document %d: %v\n%s", i, err, doc)
			}
			got, err := canonical(lines[i])
			if err != nil || got != want {
				mismatches++
				if mismatches <= 3 {
					t.Errorf("%s: document %d differs\n--- input\n%s\n--- Go\n%s\n--- Lua\n%s", lua.Version, i, doc, want, lines[i])
				}
			}
		}
		if mismatches > 0 {
			t.Errorf("%s: %d/%d documents differ", lua.Version, mismatches, len(docs))
		}
	}
}

// canonical decodes text with Go and writes it back in one fixed form.
func canonical(text string) (string, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	var b bytes.Buffer
	writeCanonical(&b, v)
	return b.String(), nil
}

func writeCanonical(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case json.Number:
		b.WriteString(normalNumber(string(x)))
	case string:
		b.WriteString(strconv.QuoteToASCII(x))
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonical(b, e)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.QuoteToASCII(k))
			b.WriteByte(':')
			writeCanonical(b, x[k])
		}
		b.WriteByte('}')
	}
}

// normalNumber: an integer within ±2^53 as itself, anything else as the
// float64 it is.
func normalNumber(s string) string {
	if !strings.ContainsAny(s, ".eE") {
		if n, ok := new(big.Int).SetString(s, 10); ok && n.CmpAbs(big.NewInt(1<<53)) <= 0 {
			return n.String()
		}
	}
	f, _ := strconv.ParseFloat(s, 64)
	if f == 0 {
		f = 0 // -0 and 0 are one value to Go's encoder as well
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// genValue writes a random JSON value, with random spacing, escapes and
// number forms; containers nest at most 20 deep.
func genValue(r *rand.Rand, b *strings.Builder, depth int) {
	space := func() {
		for i := r.Intn(3); i > 0; i-- {
			b.WriteByte(" \t\n\r"[r.Intn(4)])
		}
	}
	space()
	kind := r.Intn(10)
	if depth >= 20 && kind >= 7 {
		kind = r.Intn(7)
	}
	switch kind {
	case 0:
		b.WriteString("null")
	case 1:
		b.WriteString([]string{"true", "false"}[r.Intn(2)])
	case 2, 3:
		b.WriteString(genNumber(r))
	case 4, 5, 6:
		genString(r, b)
	case 7, 8:
		b.WriteByte('[')
		n := r.Intn(6)
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			genValue(r, b, depth+1)
		}
		space()
		b.WriteByte(']')
	default:
		b.WriteByte('{')
		n := r.Intn(6)
		used := map[string]bool{}
		for i := 0; i < n; i++ {
			var k strings.Builder
			genString(r, &k)
			if used[k.String()] {
				continue
			}
			used[k.String()] = true
			if len(used) > 1 {
				b.WriteByte(',')
			}
			space()
			b.WriteString(k.String())
			space()
			b.WriteByte(':')
			genValue(r, b, depth+1)
		}
		space()
		b.WriteByte('}')
	}
	space()
}

func genNumber(r *rand.Rand) string {
	sign := ""
	if r.Intn(3) == 0 {
		sign = "-"
	}
	switch r.Intn(7) {
	case 0:
		return sign + "0"
	case 1:
		return sign + strconv.FormatInt(r.Int63n(1000), 10)
	case 2:
		return sign + strconv.FormatInt(r.Int63(), 10)
	case 3: // past int64, or past 2^53
		return sign + strconv.FormatUint(r.Uint64(), 10) + strconv.Itoa(r.Intn(1000))
	case 4:
		return sign + strconv.Itoa(r.Intn(100000)) + "." + strconv.Itoa(r.Intn(100000))
	case 5:
		return sign + strconv.Itoa(1+r.Intn(9)) + "." + strconv.Itoa(r.Intn(1000)) + []string{"e", "E"}[r.Intn(2)] +
			[]string{"", "+", "-"}[r.Intn(3)] + strconv.Itoa(r.Intn(300))
	default:
		f := r.NormFloat64() * math.Pow(10, float64(r.Intn(40)-20))
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
}

func genString(r *rand.Rand, b *strings.Builder) {
	b.WriteByte('"')
	for i := r.Intn(12); i > 0; i-- {
		switch r.Intn(8) {
		case 0:
			b.WriteString([]string{`\"`, `\\`, `\/`, `\b`, `\f`, `\n`, `\r`, `\t`}[r.Intn(8)])
		case 1:
			fmt.Fprintf(b, `\u%04x`, r.Intn(0xD800))
		case 2: // a surrogate pair
			cp := 0x10000 + r.Intn(0x100000)
			v := cp - 0x10000
			fmt.Fprintf(b, `\u%04X\u%04x`, 0xD800+v>>10, 0xDC00+v&0x3FF)
		case 3: // raw UTF-8
			var cp rune
			for cp == 0 || (cp >= 0xD800 && cp <= 0xDFFF) {
				cp = rune(0x80 + r.Intn(0x10FFFF-0x80))
			}
			var buf [4]byte
			b.Write(buf[:utf8.EncodeRune(buf[:], cp)])
		default:
			b.WriteByte(byte(' ' + r.Intn(95)))
			if b.String()[b.Len()-1] == '"' || b.String()[b.Len()-1] == '\\' {
				s := b.String()
				b.Reset()
				b.WriteString(s[:len(s)-1] + "x")
			}
		}
	}
	b.WriteByte('"')
}
