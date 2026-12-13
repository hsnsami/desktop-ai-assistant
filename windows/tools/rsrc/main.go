// rsrc: Windows uygulamasına simge, manifest ve sürüm bilgisini gömen COFF nesnesi (.syso) üretir.
// Go bağlayıcısı paket klasöründeki *.syso dosyasını kendiliğinden ekler. Dış araç yok (rc.exe, windres).
//
//	go run ./tools/rsrc -ico ../shared/simge/aiasor.ico -manifest AIaSor.manifest -version 0.1.0 -o rsrc_windows_amd64.syso
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
	language    = 0x0409
)

type resource struct {
	kind, id int
	data     []byte
}

func readIcon(path string) (images [][]byte, group []byte, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if len(raw) < 6 || binary.LittleEndian.Uint16(raw[2:]) != 1 {
		return nil, nil, errors.New("geçersiz .ico")
	}
	count := int(binary.LittleEndian.Uint16(raw[4:]))
	var g bytes.Buffer
	binary.Write(&g, binary.LittleEndian, [3]uint16{0, 1, uint16(count)})
	for i := 0; i < count; i++ {
		entry := raw[6+16*i : 22+16*i]
		size := binary.LittleEndian.Uint32(entry[8:])
		offset := binary.LittleEndian.Uint32(entry[12:])
		if int(offset+size) > len(raw) {
			return nil, nil, errors.New("bozuk .ico")
		}
		images = append(images, raw[offset:offset+size])
		g.Write(entry[:8])                                 // genişlik, yükseklik, renk, ayrılmış, düzlem, bit
		binary.Write(&g, binary.LittleEndian, size)        // dwBytesInRes
		binary.Write(&g, binary.LittleEndian, uint16(i+1)) // nID
	}
	return images, g.Bytes(), nil
}

// ---------------------------------------------------------------- sürüm bilgisi (VS_VERSIONINFO)

func utf16z(s string) []byte {
	var b bytes.Buffer
	for _, u := range utf16.Encode([]rune(s)) {
		binary.Write(&b, binary.LittleEndian, u)
	}
	b.Write([]byte{0, 0})
	return b.Bytes()
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// node: wLength, wValueLength, wType, szKey, dolgu, Value, dolgu, Children.
func node(key string, value []byte, valueLength uint16, text bool, children ...[]byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0, 0})
	binary.Write(&b, binary.LittleEndian, valueLength)
	kind := uint16(0)
	if text {
		kind = 1
	}
	binary.Write(&b, binary.LittleEndian, kind)
	b.Write(utf16z(key))
	pad4(&b)
	b.Write(value)
	for _, child := range children {
		pad4(&b)
		b.Write(child)
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out, uint16(len(out)))
	return out
}

func versionInfo(version string) []byte {
	parts := [4]uint16{}
	for i, part := range strings.SplitN(version, ".", 4) {
		n, _ := strconv.Atoi(part)
		parts[i] = uint16(n)
	}
	ms := uint32(parts[0])<<16 | uint32(parts[1])
	ls := uint32(parts[2])<<16 | uint32(parts[3])
	var fixed bytes.Buffer
	binary.Write(&fixed, binary.LittleEndian, []uint32{0xFEEF04BD, 0x00010000, ms, ls, ms, ls, 0x3F, 0, 0x40004, 1, 0, 0, 0})
	dotted := fmt.Sprintf("%d.%d.%d.%d", parts[0], parts[1], parts[2], parts[3])
	strs := [][2]string{
		{"CompanyName", "AI’a Sor"},
		{"FileDescription", "AI’a Sor"},
		{"FileVersion", dotted},
		{"InternalName", "AIaSor"},
		{"OriginalFilename", "AIaSor.exe"},
		{"ProductName", "AI’a Sor"},
		{"ProductVersion", dotted},
	}
	var strings [][]byte
	for _, s := range strs {
		value := utf16z(s[1])
		strings = append(strings, node(s[0], value, uint16(len(value)/2), true))
	}
	table := node("040904B0", nil, 0, true, strings...)
	stringInfo := node("StringFileInfo", nil, 0, true, table)
	translation := []byte{0x09, 0x04, 0xB0, 0x04}
	varInfo := node("VarFileInfo", nil, 0, true, node("Translation", translation, 4, false))
	return node("VS_VERSION_INFO", fixed.Bytes(), uint16(fixed.Len()), false, stringInfo, varInfo)
}

// ---------------------------------------------------------------- COFF

// build: .rsrc bölümü (Tür → Ad → Dil → veri), veri girdilerinin adresleri için ADDR32NB yer değişimleri.
func build(resources []resource, machine uint16, relocationType uint16) []byte {
	kinds := map[int][]resource{}
	for _, r := range resources {
		kinds[r.kind] = append(kinds[r.kind], r)
	}
	var kindIDs []int
	for kind := range kinds {
		kindIDs = append(kindIDs, kind)
		sort.Slice(kinds[kind], func(i, j int) bool { return kinds[kind][i].id < kinds[kind][j].id })
	}
	sort.Ints(kindIDs)

	dirSize := func(entries int) int { return 16 + 8*entries }
	// Yerleşim: kök dizin, tür dizinleri, ad dizinleri (her biri tek dil girdisi), veri girdileri, veriler.
	offset := dirSize(len(kindIDs))
	typeDir := map[int]int{}
	for _, kind := range kindIDs {
		typeDir[kind] = offset
		offset += dirSize(len(kinds[kind]))
	}
	nameDir := map[[2]int]int{}
	for _, kind := range kindIDs {
		for _, r := range kinds[kind] {
			nameDir[[2]int{kind, r.id}] = offset
			offset += dirSize(1)
		}
	}
	dataEntry := map[[2]int]int{}
	for _, kind := range kindIDs {
		for _, r := range kinds[kind] {
			dataEntry[[2]int{kind, r.id}] = offset
			offset += 16
		}
	}
	dataAt := map[[2]int]int{}
	for _, kind := range kindIDs {
		for _, r := range kinds[kind] {
			offset = (offset + 7) &^ 7
			dataAt[[2]int{kind, r.id}] = offset
			offset += len(r.data)
		}
	}
	section := make([]byte, (offset+7)&^7)
	le := binary.LittleEndian
	directory := func(at, ids int) {
		le.PutUint16(section[at+14:], uint16(ids)) // NumberOfIdEntries
	}
	entry := func(at, index, id, target int, subdirectory bool) {
		position := at + 16 + 8*index
		le.PutUint32(section[position:], uint32(id))
		value := uint32(target)
		if subdirectory {
			value |= 0x80000000
		}
		le.PutUint32(section[position+4:], value)
	}
	directory(0, len(kindIDs))
	var relocations []int
	for i, kind := range kindIDs {
		entry(0, i, kind, typeDir[kind], true)
		directory(typeDir[kind], len(kinds[kind]))
		for j, r := range kinds[kind] {
			key := [2]int{kind, r.id}
			entry(typeDir[kind], j, r.id, nameDir[key], true)
			directory(nameDir[key], 1)
			entry(nameDir[key], 0, language, dataEntry[key], false)
			le.PutUint32(section[dataEntry[key]:], uint32(dataAt[key])) // bağlayıcı RVA'ya çevirir
			le.PutUint32(section[dataEntry[key]+4:], uint32(len(r.data)))
			relocations = append(relocations, dataEntry[key])
			copy(section[dataAt[key]:], r.data)
		}
	}

	var out bytes.Buffer
	const headerSize, sectionHeaderSize = 20, 40
	rawAt := headerSize + sectionHeaderSize
	relocAt := rawAt + len(section)
	symbolAt := relocAt + 10*len(relocations)
	binary.Write(&out, le, machine)
	binary.Write(&out, le, uint16(1))            // NumberOfSections
	binary.Write(&out, le, uint32(0))            // TimeDateStamp
	binary.Write(&out, le, uint32(symbolAt))     // PointerToSymbolTable
	binary.Write(&out, le, uint32(1))            // NumberOfSymbols
	binary.Write(&out, le, uint16(0))            // SizeOfOptionalHeader
	binary.Write(&out, le, uint16(0))            // Characteristics
	out.Write([]byte(".rsrc\x00\x00\x00"))       // Name
	binary.Write(&out, le, uint32(0))            // VirtualSize
	binary.Write(&out, le, uint32(0))            // VirtualAddress
	binary.Write(&out, le, uint32(len(section))) // SizeOfRawData
	binary.Write(&out, le, uint32(rawAt))        // PointerToRawData
	binary.Write(&out, le, uint32(relocAt))      // PointerToRelocations
	binary.Write(&out, le, uint32(0))            // PointerToLinenumbers
	binary.Write(&out, le, uint16(len(relocations)))
	binary.Write(&out, le, uint16(0))
	binary.Write(&out, le, uint32(0x40000040)) // INITIALIZED_DATA | MEM_READ
	out.Write(section)
	for _, at := range relocations {
		binary.Write(&out, le, uint32(at))
		binary.Write(&out, le, uint32(0)) // sembol 0: .rsrc
		binary.Write(&out, le, relocationType)
	}
	out.Write([]byte(".rsrc\x00\x00\x00"))
	binary.Write(&out, le, uint32(0)) // Value
	binary.Write(&out, le, int16(1))  // SectionNumber
	binary.Write(&out, le, uint16(0)) // Type
	out.WriteByte(3)                  // IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)                  // NumberOfAuxSymbols
	binary.Write(&out, le, uint32(4)) // boş dize tablosu
	return out.Bytes()
}

func main() {
	icon := flag.String("ico", "", ".ico dosyası")
	manifest := flag.String("manifest", "", "manifest dosyası")
	version := flag.String("version", "0.1.0", "sürüm")
	arch := flag.String("arch", "amd64", "amd64 ya da arm64")
	output := flag.String("o", "rsrc_windows_amd64.syso", "çıktı")
	flag.Parse()
	images, group, err := readIcon(*icon)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rsrc:", err)
		os.Exit(1)
	}
	var resources []resource
	for i, image := range images {
		resources = append(resources, resource{rtIcon, i + 1, image})
	}
	resources = append(resources, resource{rtGroupIcon, 1, group})
	data, err := os.ReadFile(*manifest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rsrc:", err)
		os.Exit(1)
	}
	resources = append(resources, resource{rtManifest, 1, data})
	resources = append(resources, resource{rtVersion, 1, versionInfo(*version)})
	machine, relocation := uint16(0x8664), uint16(3) // IMAGE_REL_AMD64_ADDR32NB
	if *arch == "arm64" {
		machine, relocation = 0xAA64, 2 // IMAGE_REL_ARM64_ADDR32NB
	}
	if err := os.WriteFile(*output, build(resources, machine, relocation), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "rsrc:", err)
		os.Exit(1)
	}
}
