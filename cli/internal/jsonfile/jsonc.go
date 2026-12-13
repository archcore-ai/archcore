package jsonfile

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// NormalizeJSONC masks comments, trailing commas and a UTF-8 BOM with spaces.
// Decoder offsets then refer to the original file, including multibyte text.
func NormalizeJSONC(data []byte) []byte {
	out := bytes.Clone(data)
	if bytes.HasPrefix(out, []byte("\xef\xbb\xbf")) {
		copy(out, "   ")
	}
	last := -1
	for i := 0; i < len(out); {
		switch out[i] {
		case '"':
			last = i
			i = stringEnd(out, i)
			continue
		case ' ', '\n', '\r', '\t':
			i++
			continue
		case '/':
			start := i
			switch {
			case bytes.HasPrefix(out[i:], []byte("//")):
				for i < len(out) && out[i] != '\n' && out[i] != '\r' {
					i++
				}
			case bytes.HasPrefix(out[i:], []byte("/*")):
				end := bytes.Index(out[i+2:], []byte("*/"))
				if end < 0 {
					return nil
				}
				i += end + 4
			default:
				return nil
			}
			for j := start; j < i; j++ {
				out[j] = ' '
			}
			continue
		case '}', ']':
			if last >= 0 && out[last] == ',' {
				out[last] = ' '
			}
		}
		last = i
		i++
	}
	return out
}

// stringEnd returns the index just past the JSON string that opens at start.
func stringEnd(data []byte, start int) int {
	for i := start + 1; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(data)
}

// EnsureJSONCEntry adds one missing member without re-encoding user fields.
// Like ReadOrBackup, it reports whether it saved an invalid config.
func EnsureJSONCEntry(path, section, key string, value any) (bool, error) {
	data, err := readConfig(path)
	if err != nil {
		return false, err
	}
	clean := NormalizeJSONC(data)
	backedUp := false
	if !json.Valid(clean) {
		if err := backupInvalid(path, data); err != nil {
			return false, err
		}
		backedUp = true
		data = []byte("{}\n")
		clean = data
	}
	updated, err := insertJSONCEntry(data, clean, section, key, value)
	if err != nil {
		return backedUp, fmt.Errorf("adding %s.%s to %s: %w", section, key, path, err)
	}
	if updated == nil {
		return backedUp, nil
	}
	if !json.Valid(NormalizeJSONC(updated)) {
		return backedUp, fmt.Errorf("checking %s: invalid JSONC after insertion", path)
	}
	return backedUp, WriteThroughSymlink(path, updated)
}

func insertJSONCEntry(data, clean []byte, section, key string, value any) ([]byte, error) {
	start, raw, err := jsoncSection(clean, section)
	if err != nil {
		return nil, err
	}
	var members map[string]json.RawMessage
	if raw != nil {
		if err := json.Unmarshal(raw, &members); err != nil {
			return nil, fmt.Errorf("reading section: %w", err)
		}
		if _, found := members[key]; found {
			return nil, nil
		}
	}
	entry := map[string]any{key: value}
	if raw == nil {
		entry = map[string]any{section: entry}
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return nil, fmt.Errorf("encoding entry: %w", err)
	}
	if bytes.Equal(raw, []byte("null")) {
		return bytes.Join([][]byte{data[:start], encoded, data[start+len(raw):]}, nil), nil
	}
	// Insert just inside the opening brace. Existing comments stay attached
	// to the original first key even when the object has a trailing comma.
	pos := start + 1
	field := encoded[1 : len(encoded)-1]
	if bytes.TrimSpace(clean[pos:])[0] != '}' {
		field = append(field, ',')
	}
	return bytes.Join([][]byte{data[:pos], field, data[pos:]}, nil), nil
}

// jsoncSection returns the section value's start and bytes. When absent,
// the opening brace of the root is the insertion point.
func jsoncSection(clean []byte, section string) (int, json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(clean))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return 0, nil, fmt.Errorf("expected a config object")
	}
	start := int(decoder.InputOffset()) - 1
	var found json.RawMessage
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return 0, nil, fmt.Errorf("reading key: %w", err)
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return 0, nil, fmt.Errorf("reading config value: %w", err)
		}
		if key == section {
			if found != nil {
				return 0, nil, fmt.Errorf("duplicate %s section", section)
			}
			start = int(decoder.InputOffset()) - len(raw)
			found = raw
		}
	}
	return start, found, nil
}
