package pbscommon

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

// solaris114RW is SUNWattr_rw of a file with hidden and system set, as
// Solaris 11.4 handed it out (restore matrix run 48919938788, 12 Dec 2026),
// 16 bytes a line.
const solaris114RW = "" +
	"01010000000000000000000100000020" +
	"0000002800000008726561646f6e6c79" +
	"00000015000000010000000000000020" +
	"000000200000000668696464656e0000" +
	"00000015000000010000000100000020" +
	"000000200000000673797374656d0000" +
	"00000015000000010000000100000020" +
	"00000020000000076172636869766500" +
	"00000015000000010000000100000024" +
	"0000002800000009696d6d757461626c" +
	"65000000000000150000000100000000" +
	"0000002000000028000000086e6f756e" +
	"6c696e6b000000150000000100000000" +
	"00000024000000280000000a61707065" +
	"6e646f6e6c7900000000001500000001" +
	"00000000000000200000002000000006" +
	"6e6f64756d7000000000001500000001" +
	"0000000000000028000000280000000e" +
	"61765f71756172616e74696e65640000" +
	"00000015000000010000000000000024" +
	"000000280000000b61765f6d6f646966" +
	"69656400000000150000000100000001" +
	"00000030000000280000000663727469" +
	"6d650000000000100000000200000002" +
	"000000006b1cb397000000001ed00bd7" +
	"000000200000002000000007" + "6f66666c" +
	"696e6500000000150000000100000000" +
	"00000020000000200000000673706172" +
	"73650000000000150000000100000000" +
	"00000024000000280000000973656e73" +
	"69746976650000000000001500000001" +
	"000000000000000000000000"

func TestSolSysAttrsSolaris114(t *testing.T) {
	raw, err := hex.DecodeString(solaris114RW)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 508 {
		t.Fatalf("fixture of %d bytes, not 508", len(raw))
	}
	a, err := DecodeSolSysAttrs(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(a.Set(), ","); got != "archive,av_modified,hidden,system" {
		t.Errorf("Set = %q", got)
	}
	if len(a.Bools) != 13 || a.Bools["readonly"] || !reflect.DeepEqual(a.Crtime, []uint64{0x6b1cb397, 0x1ed00bd7}) {
		t.Errorf("decoded %v, crtime %v", a.Bools, a.Crtime)
	}
	// Our encoder lays a pair out as the system did: "readonly" first in the
	// system's list, 32 bytes packed, 40 unpacked.
	b := EncodeSolSysAttrs(map[string]bool{"readonly": false}, nil)
	if !bytes.Equal(b[:12], raw[:12]) || !bytes.Equal(b[12:44], raw[12:44]) || !bytes.Equal(b[44:], make([]byte, 8)) {
		t.Errorf("encoded % x\nsystem  % x", b, raw[:44])
	}
	// And crtime: the system's 48-byte pair at 0x160.
	c := EncodeSolSysAttrs(nil, []uint64{0x6b1cb397, 0x1ed00bd7})
	if !bytes.Equal(c[12:60], raw[0x160:0x190]) {
		t.Errorf("crtime encoded % x\nsystem % x", c[12:60], raw[0x160:0x190])
	}
}

func TestSolSysAttrsRoundTrip(t *testing.T) {
	bools := map[string]bool{"hidden": true, "readonly": false, "immutable": true}
	b := EncodeSolSysAttrs(bools, []uint64{1796439470, 301003515})
	// XDR, version 0, NV_UNIQUE_NAME, the first pair at offset 12.
	if !bytes.Equal(b[:12], []byte{1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}) {
		t.Fatalf("head % x", b[:12])
	}
	// "hidden" comes first (sorted): sizes 32 packed, 32 unpacked.
	if size := binary.BigEndian.Uint32(b[12:]); size != 32 {
		t.Errorf("first pair %d bytes", size)
	}
	if !bytes.Equal(b[len(b)-8:], make([]byte, 8)) {
		t.Errorf("no end mark: % x", b[len(b)-8:])
	}
	a, err := DecodeSolSysAttrs(b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Bools, bools) || !reflect.DeepEqual(a.Crtime, []uint64{1796439470, 301003515}) {
		t.Errorf("decoded %+v", a)
	}
	if got := strings.Join(a.Set(), ","); got != "hidden,immutable" {
		t.Errorf("Set = %q", got)
	}
	// Only the creation time.
	if a, err := DecodeSolSysAttrs(EncodeSolSysAttrs(nil, []uint64{5, 6})); err != nil || len(a.Bools) != 0 || a.Crtime[1] != 6 {
		t.Errorf("crtime alone: %+v %v", a, err)
	}
}

// nvPairBytes builds one pair in native little-endian layout, for lists the
// encoder does not make (strings, embedded lists).
func nvPairBytes(name string, typ uint32, nelem int, val []byte) []byte {
	bo := binary.LittleEndian
	size := nvAlign(16+len(name)+1) + nvAlign(len(val))
	b := bo.AppendUint32(nil, uint32(size))
	b = bo.AppendUint16(b, uint16(len(name)+1))
	b = bo.AppendUint16(b, 0)
	b = bo.AppendUint32(b, uint32(nelem))
	b = bo.AppendUint32(b, typ)
	b = append(b, name...)
	b = append(b, 0)
	for len(b) < nvAlign(16+len(name)+1) {
		b = append(b, 0)
	}
	b = append(b, val...)
	for len(b) < size {
		b = append(b, 0)
	}
	return b
}

// The read-write view as the system lists it: the owner's SID as an
// embedded list (its pairs after the pair, with their own end), a scan stamp
// as a byte array, then more booleans. All but the booleans are passed over.
func TestSolSysAttrsDecodeEmbedded(t *testing.T) {
	bo := binary.LittleEndian
	b := []byte{0, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0}
	b = append(b, nvPairBytes("archive", nvTypeBooleanValue, 1, bo.AppendUint32(nil, 1))...)
	b = append(b, nvPairBytes("ownersid", nvTypeNvlist, 1, make([]byte, 24))...)
	b = append(b, nvPairBytes("domain", 9, 1, []byte("S-1-5-21\x00"))...) // string
	b = append(b, nvPairBytes("hidden", nvTypeBooleanValue, 1, bo.AppendUint32(nil, 1))...)
	b = append(b, 0, 0, 0, 0) // end of the embedded list
	b = append(b, nvPairBytes("av_scanstamp", 26, 32, make([]byte, 32))...)
	b = append(b, nvPairBytes("readonly", nvTypeBooleanValue, 1, bo.AppendUint32(nil, 0))...)
	b = append(b, 0, 0, 0, 0)
	a, err := DecodeSolSysAttrs(b)
	if err != nil {
		t.Fatal(err)
	}
	// "hidden" inside the SID list is not one of the file's attributes.
	if !reflect.DeepEqual(a.Bools, map[string]bool{"archive": true, "readonly": false}) {
		t.Errorf("decoded %+v", a.Bools)
	}
	for _, cut := range []int{3, 13, 30, len(b) - 9, len(b) - 2} {
		if _, err := DecodeSolSysAttrs(b[:cut]); err == nil {
			t.Errorf("cut at %d: no error", cut)
		}
	}
	if _, err := DecodeSolSysAttrs(append([]byte{1}, b[1:]...)); err == nil {
		t.Error("a native list read as XDR")
	}
	if _, err := DecodeSolSysAttrs(append([]byte{7}, b[1:]...)); err == nil {
		t.Error("unknown encoding read")
	}
	// The XDR list cut short anywhere is an error too.
	x := EncodeSolSysAttrs(map[string]bool{"hidden": true}, []uint64{1, 2})
	for _, cut := range []int{13, 20, 40, len(x) - 9, len(x) - 3} {
		if _, err := DecodeSolSysAttrs(x[:cut]); err == nil {
			t.Errorf("XDR cut at %d: no error", cut)
		}
	}
}

func TestSolAttrChanges(t *testing.T) {
	cur := map[string]bool{"archive": true, "av_modified": true, "hidden": false, "immutable": false, "nodump": false, "readonly": false}
	rec := []string{"av_modified", "hidden", "immutable", "nodump", "offline"}
	set, left := SolAttrChanges(rec, cur, false)
	// archive was not recorded: cleared. offline is not listed here: left alone.
	if !reflect.DeepEqual(set, map[string]bool{"archive": false, "hidden": true}) || strings.Join(left, ",") != "immutable,nodump" {
		t.Errorf("user: set %v, left %v", set, left)
	}
	set, left = SolAttrChanges(rec, cur, true)
	if !reflect.DeepEqual(set, map[string]bool{"archive": false, "hidden": true, "immutable": true, "nodump": true}) || len(left) != 0 {
		t.Errorf("root: set %v, left %v", set, left)
	}
	if set, left := SolAttrChanges([]string{"archive", "av_modified"}, cur, false); set != nil || left != nil {
		t.Errorf("unchanged: set %v, left %v", set, left)
	}
}
