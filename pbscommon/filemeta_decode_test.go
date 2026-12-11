package pbscommon

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The decoder that reads one entry at a time makes what json.Unmarshal makes
// of the same text, for the details as written and for the odd forms older or
// newer versions, or a damaged file, could have.
func TestDecodeFileMetaStreamMatchesUnmarshal(t *testing.T) {
	var written bytes.Buffer
	if err := WriteFileMetaJSON(&written, bigMeta(300)); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(bigMeta(50))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"written":            written.String(),
		"encoding/json":      string(encoded),
		"null":               `null`,
		"empty":              `{}`,
		"archives null":      `{"version":1,"archives":null}`,
		"archives empty":     `{"archives":{}}`,
		"archive null":       `{"archives":{"a":null}}`,
		"entries null":       `{"archives":{"a":{"version":1,"entries":null}}}`,
		"entries empty":      `{"archives":{"a":{"entries":[]}}}`,
		"no entries":         `{"archives":{"a":{"sddl":["D:"]}}}`,
		"entries first":      `{"archives":{"a":{"entries":[{"p":"x","s":0,"a":32}],"collected":1,"host":"h"}},"host":"top"}`,
		"count too large":    `{"archives":{"a":{"collected":5,"entries":[{"p":"x"}]}}}`,
		"count not a number": `{"archives":{"a":{"collected":"many","entries":[{"p":"x"}]}}}`,
		"other case":         `{"Archives":{"a":{"Entries":[{"p":"x"}],"Host":"h"}},"MACHINE_ID":"m"}`,
		"unknown fields":     `{"later":{"a":[1,2]},"archives":{"a":{"new":true,"entries":[{"p":"x","zz":[1]}]}},"machine_id":"m"}`,
		"archives twice":     `{"archives":{"a":{"entries":[{"p":"x"}]}},"archives":{"b":{"entries":[]}}}`,
		"escaped names":      `{"archives":{"a\"bé":{"host":"é\n","entries":[{"p":"d\\e\u0000"}]}}}`,
		"white space":        " \n{ \"archives\" : { \"a\" : { \"entries\" : [ { \"p\" : \"x\" } ] } } }\n",
		"bad archive":        `{"archives":{"a":5}}`,
		"bad entries":        `{"archives":{"a":{"entries":{}}}}`,
		"bad entry":          `{"archives":{"a":{"entries":[{"p":5}]}}}`,
		"bad field":          `{"version":"one","archives":{}}`,
		"not an object":      `[1]`,
		"cut short":          `{"archives":{"a":{"entries":[{"p":"x"}`,
		"data after":         `{"archives":{}} {}`,
		"empty text":         ``,
	}
	for name, text := range cases {
		var want CombinedBackupFileMeta
		werr := json.Unmarshal([]byte(text), &want)
		got, gerr := decodeFileMetaStream(strings.NewReader(text), true, nil)
		if (werr != nil) != (gerr != nil) {
			t.Errorf("%s: json.Unmarshal error %v, stream error %v", name, werr, gerr)
			continue
		}
		if werr != nil {
			continue
		}
		if !reflect.DeepEqual(*got, want) {
			t.Errorf("%s: decoded\n%+v\nwant\n%+v", name, *got, want)
		}
	}
}

// The store was read with json.Decoder, which leaves what follows the details
// alone; it still is.
func TestDecodeFileMetaJSONAllowsDataAfter(t *testing.T) {
	m, err := decodeFileMetaJSON(strings.NewReader(`{"host":"h","archives":{}} junk`), nil)
	if err != nil || m.Host != "h" {
		t.Errorf("m=%+v err=%v", m, err)
	}
}

// A count of entries is only room made in advance: the list holds what was
// read.
func TestDecodeFileMetaStreamUsesCount(t *testing.T) {
	m, err := decodeFileMetaStream(strings.NewReader(`{"archives":{"a":{"collected":1000,"entries":[{"p":"x"},{"p":"y"}]}}}`), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := m.Archives["a"].Entries
	if len(e) != 2 || cap(e) != 1000 || e[1].Path != "y" {
		t.Errorf("len %d cap %d", len(e), cap(e))
	}
}
