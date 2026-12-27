package control

import (
	"encoding/binary"
	"math"
	"strings"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// OSCMessage è un messaggio OSC 1.0 decodificato. Gli argomenti sono int32,
// float32, string o bool (T/F).
type OSCMessage struct {
	Address string
	Args    []any
}

var errOSC = i18n.NewError("err.osc_malformed")

// ParseOSC decodifica un pacchetto OSC (messaggio o bundle, anche annidato).
// I timetag dei bundle si ignorano.
func ParseOSC(b []byte) ([]OSCMessage, error) {
	return parseOSC(b, 0)
}

func parseOSC(b []byte, depth int) ([]OSCMessage, error) {
	if depth > 8 || len(b) == 0 || len(b)%4 != 0 {
		return nil, errOSC
	}
	if b[0] == '#' {
		tag, rest, err := oscString(b)
		if err != nil || tag != "#bundle" || len(rest) < 8 {
			return nil, errOSC
		}
		rest = rest[8:] // timetag
		var out []OSCMessage
		for len(rest) > 0 {
			if len(rest) < 4 {
				return nil, errOSC
			}
			n := int(binary.BigEndian.Uint32(rest))
			if n < 0 || n > len(rest)-4 {
				return nil, errOSC
			}
			msgs, err := parseOSC(rest[4:4+n], depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, msgs...)
			rest = rest[4+n:]
		}
		return out, nil
	}
	m, err := parseOSCMessage(b)
	if err != nil {
		return nil, err
	}
	return []OSCMessage{m}, nil
}

func parseOSCMessage(b []byte) (OSCMessage, error) {
	addr, rest, err := oscString(b)
	if err != nil || !strings.HasPrefix(addr, "/") {
		return OSCMessage{}, errOSC
	}
	m := OSCMessage{Address: addr}
	if len(rest) == 0 {
		return m, nil // messaggio senza argomenti né type tag (OSC 1.0 vecchio)
	}
	tags, rest, err := oscString(rest)
	if err != nil || !strings.HasPrefix(tags, ",") {
		return OSCMessage{}, errOSC
	}
	for _, t := range tags[1:] {
		switch t {
		case 'i', 'f':
			if len(rest) < 4 {
				return OSCMessage{}, errOSC
			}
			v := binary.BigEndian.Uint32(rest)
			if t == 'i' {
				m.Args = append(m.Args, int32(v))
			} else {
				m.Args = append(m.Args, math.Float32frombits(v))
			}
			rest = rest[4:]
		case 's':
			var s string
			if s, rest, err = oscString(rest); err != nil {
				return OSCMessage{}, err
			}
			m.Args = append(m.Args, s)
		case 'T':
			m.Args = append(m.Args, true)
		case 'F':
			m.Args = append(m.Args, false)
		case 'N', 'I':
			m.Args = append(m.Args, nil)
		default:
			return OSCMessage{}, errOSC // tipi non gestiti (blob, double…)
		}
	}
	return m, nil
}

// oscString legge una stringa OSC (terminata da 0 e allineata a 4 byte).
func oscString(b []byte) (string, []byte, error) {
	i := 0
	for i < len(b) && b[i] != 0 {
		i++
	}
	if i == len(b) {
		return "", nil, errOSC
	}
	n := (i + 4) &^ 3
	if n > len(b) {
		return "", nil, errOSC
	}
	return string(b[:i]), b[n:], nil
}

// EncodeOSC codifica un messaggio (usato dai test e per provare un server).
func EncodeOSC(m OSCMessage) []byte {
	str := func(s string) []byte {
		b := append([]byte(s), 0)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		return b
	}
	tags := ","
	var data []byte
	for _, a := range m.Args {
		switch v := a.(type) {
		case int32:
			tags += "i"
			data = binary.BigEndian.AppendUint32(data, uint32(v))
		case int:
			tags += "i"
			data = binary.BigEndian.AppendUint32(data, uint32(int32(v)))
		case float32:
			tags += "f"
			data = binary.BigEndian.AppendUint32(data, math.Float32bits(v))
		case float64:
			tags += "f"
			data = binary.BigEndian.AppendUint32(data, math.Float32bits(float32(v)))
		case string:
			tags += "s"
			data = append(data, str(v)...)
		case bool:
			if v {
				tags += "T"
			} else {
				tags += "F"
			}
		}
	}
	out := append(str(m.Address), str(tags)...)
	return append(out, data...)
}

// EncodeBundle codifica un bundle con i pacchetti indicati.
func EncodeBundle(packets ...[]byte) []byte {
	out := append([]byte("#bundle\x00"), make([]byte, 8)...)
	for _, p := range packets {
		out = binary.BigEndian.AppendUint32(out, uint32(len(p)))
		out = append(out, p...)
	}
	return out
}

// argNumber legge un argomento numerico (int o float).
func argNumber(a any) (float64, bool) {
	switch v := a.(type) {
	case int32:
		return float64(v), true
	case float32:
		return float64(v), true
	}
	return 0, false
}

// argBool legge un argomento booleano: T/F o un numero (≠ 0 = vero).
func argBool(a any) (bool, bool) {
	if b, ok := a.(bool); ok {
		return b, true
	}
	if n, ok := argNumber(a); ok {
		return n != 0, true
	}
	return false, false
}
