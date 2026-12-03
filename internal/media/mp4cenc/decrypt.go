// Package mp4cenc decrypts CENC-AES-CTR encrypted fMP4 files.
//
// Ported from hongguo-downloader's decryptMp4Buffer / decryptSample /
// rebuildMoov (src/native/hongguo.js). Handles single-file encrypted fMP4
// by per-sample AES-128-CTR decryption plus moov box rebuild that strips
// encryption metadata (senc / saio / saiz / sgp[db] / encv → avc1|hvc1,
// enca → mp4a).
package mp4cenc

import (
	"bytes"
	"crypto/aes"
	"encoding/binary"
	"fmt"
	"io"
)

// Box is an MP4 box parsed from a byte buffer.
type Box struct {
	Typ      string
	Off      int
	Size     int
	Hdr      int
	Children []*Box
}

// aes128EcbEncrypt encrypts data with AES-128-ECB using key16.
// No padding — caller must supply data whose length is a multiple of 16.
func aes128EcbEncrypt(key16, data []byte) []byte {
	block, err := aes.NewCipher(key16)
	if err != nil {
		panic(err)
	}
	out := make([]byte, len(data))
	for i := 0; i < len(data); i += aes.BlockSize {
		block.Encrypt(out[i:i+aes.BlockSize], data[i:i+aes.BlockSize])
	}
	return out
}

// DecryptSample performs CENC-AES-CTR decryption of one sample.
// nonce is 8 bytes (the first 8 bytes of the sample's per-sample IV).
func DecryptSample(key, nonce, cipher []byte) []byte {
	if len(cipher) == 0 {
		return []byte{}
	}
	nblocks := (len(cipher) + 15) / 16
	full := make([]byte, nblocks*16)
	for k := 0; k < nblocks; k++ {
		copy(full[k*16:], nonce[:8])
		binary.BigEndian.PutUint64(full[k*16+8:], uint64(k))
	}
	ks := aes128EcbEncrypt(key, full)
	plain := make([]byte, len(cipher))
	for i := 0; i < len(cipher); i++ {
		plain[i] = cipher[i] ^ ks[i]
	}
	return plain
}

// parseBoxes parses MP4 boxes from data[start:end].
func parseBoxes(data []byte, start, end int) []*Box {
	var boxes []*Box
	off := start
	for off+8 <= end {
		size := binary.BigEndian.Uint32(data[off : off+4])
		typ := string(data[off+4 : off+8])
		hdr := 8
		if size == 1 {
			if off+16 > end {
				break
			}
			size = int(binary.BigEndian.Uint64(data[off+8 : off+16]))
			hdr = 16
		} else if size == 0 {
			size = end - off
		}
		if size < hdr || off+size > end {
			break
		}
		var children []*Box
		switch typ {
		case "moov", "trak", "mdia", "minf", "stbl", "edts", "dinf", "udta", "meta":
			children = parseBoxes(data, off+hdr, off+size)
		}
		boxes = append(boxes, &Box{Typ: typ, Off: off, Size: size, Hdr: hdr, Children: children})
		off += size
	}
	return boxes
}

// rebuildMoov rebuilds the moov box: removes encryption sub-boxes and
// rewrites stsd entries so encv→avc1/hvc1 and enca→mp4a. Also patches
// stco offsets by a delta equal to (oldMoovSize - newMoovSize).
func rebuildMoov(data []byte, moovOff, moovSize int, top []*Box) []byte {
	var moovBox *Box
	for _, b := range top {
		if b.Typ == "moov" {
			moovBox = b
			break
		}
	}
	if moovBox == nil {
		panic("no moov box")
	}

	clone := func(box *Box) *Box {
		c := &Box{Typ: box.Typ, Off: box.Off, Size: box.Size, Hdr: box.Hdr}
		if box.Children != nil {
			children := make([]*Box, len(box.Children))
			for i, cc := range box.Children {
				children[i] = clone(cc)
			}
			c.Children = children
		}
		return c
	}

	var prune func(box *Box) *Box
	prune = func(box *Box) *Box {
		if box.Children == nil {
			return box
		}
		var keep []*Box
		for _, c := range box.Children {
			switch c.Typ {
			case "senc", "saio", "saiz", "sgpd", "sbgp":
				continue
			}
			keep = append(keep, prune(c))
		}
		box.Children = keep
		return box
	}
	tree := prune(clone(moovBox))

	var walkChildren func(box *Box) []*Box
	walkChildren = func(box *Box) []*Box {
		var out []*Box
		for _, c := range box.Children {
			out = append(out, c)
			out = append(out, walkChildren(c)...)
		}
		return out
	}

	patches := make(map[int][]byte)
	for _, b := range walkChildren(tree) {
		if b.Typ != "stsd" {
			continue
		}
		content := b.Off + 8
		count := binary.BigEndian.Uint32(data[content+4:])
		p := content + 8
		var entries [][]byte
		for i := uint32(0); i < count; i++ {
			esize := int(binary.BigEndian.Uint32(data[p:]))
			etyp := string(data[p+4 : p+8])
			if etyp == "encv" || etyp == "enca" {
				hdrSize := 78 // encv
				if etyp == "enca" {
					hdrSize = 28
				}
				children := parseBoxes(data, p+8+hdrSize, p+esize)
				newType := "mp4a"
				if etyp == "encv" {
					var frmaType string
					for _, child := range children {
						if child.Typ == "sinf" {
							sinfChildren := parseBoxes(data, child.Off+child.Hdr, child.Off+child.Size)
							for _, sc := range sinfChildren {
								if sc.Typ == "frma" && sc.Size == sc.Hdr+4 {
									frmaType = string(data[sc.Off+sc.Hdr : sc.Off+sc.Hdr+4])
								}
							}
						}
					}
					hasAVC, hasHEVC := false, false
					for _, child := range children {
						if child.Typ == "avcC" {
							hasAVC = true
						}
						if child.Typ == "hvcC" {
							hasHEVC = true
						}
					}
					newType = frmaType
					if newType == "" {
						if hasAVC && !hasHEVC {
							newType = "avc1"
						} else if hasHEVC && !hasAVC {
							newType = "hvc1"
						}
					}
					valid := newType == "avc1" || newType == "avc3" || newType == "hvc1" || newType == "hev1"
					if !valid || ((newType[0] == 'a') != hasAVC) || ((newType[0] == 'h') != hasHEVC) {
						return nil // signal failure
					}
				}
				entry := make([]byte, 8+hdrSize)
				copy(entry[8:], data[p+8:p+8+hdrSize])
				copy(entry[4:], newType)
				var extra [][]byte
				for _, child := range children {
					if child.Typ == "sinf" {
						continue
					}
					extra = append(extra, data[child.Off:child.Off+child.Size])
				}
				fullEntry := append(entry, bytes.Join(extra, nil)...)
				binary.BigEndian.PutUint32(fullEntry, uint32(len(fullEntry)))
				entries = append(entries, fullEntry)
			} else {
				entries = append(entries, data[p:p+esize])
			}
			p += esize
		}
		stsdHdr := make([]byte, 16)
		copy(stsdHdr, data[b.Off:content+8])
		binary.BigEndian.PutUint32(stsdHdr[12:], count)
		fullStsd := append(stsdHdr, bytes.Join(entries, nil)...)
		binary.BigEndian.PutUint32(fullStsd, uint32(len(fullStsd)))
		patches[b.Off] = fullStsd
	}

	var serialize func(box *Box) []byte
	serialize = func(box *Box) []byte {
		if box.Children == nil {
			if v, ok := patches[box.Off]; ok {
				return v
			}
			return data[box.Off : box.Off+box.Size]
		}
		body := bytes.Join(func() [][]byte {
			var out [][]byte
			for _, c := range box.Children {
				out = append(out, serialize(c))
			}
			return out
		}(), nil)
		hdrb := make([]byte, box.Hdr)
		copy(hdrb, data[box.Off:box.Off+box.Hdr])
		if box.Hdr == 8 {
			binary.BigEndian.PutUint32(hdrb, uint32(8+len(body)))
		} else {
			binary.BigEndian.PutUint32(hdrb, 1)
			binary.BigEndian.PutUint64(hdrb[8:], uint64(16+len(body)))
		}
		out := append(hdrb, body...)
		return out
	}

	first := serialize(tree)
	delta := moovSize - len(first)
	for _, b := range walkChildren(tree) {
		if b.Typ == "stco" {
			nc := binary.BigEndian.Uint32(data[b.Off+12:])
			for i := uint32(0); i < nc; i++ {
				v := binary.BigEndian.Uint32(data[b.Off+16+int(i)*4:])
				if v >= uint32(moovOff+moovSize) {
					binary.BigEndian.PutUint32(data[b.Off+16+int(i)*4:], v-uint32(delta))
				}
			}
		}
	}
	return first
}

// DecryptMP4 decrypts a CENC-AES-CTR encrypted fMP4 in memory.
// Returns the decrypted MP4 bytes, or an error.
func DecryptMP4(data []byte, key []byte) ([]byte, error) {
	if len(key) != 16 {
		return nil, fmt.Errorf("decryptMp4Buffer: key must be 16 bytes, got %d", len(key))
	}
	total := len(data)
	top := parseBoxes(data, 0, total)
	var moov *Box
	for _, b := range top {
		if b.Typ == "moov" {
			moov = b
			break
		}
	}
	if moov == nil {
		return nil, fmt.Errorf("decryptMp4Buffer: no moov box found")
	}

	getBox := func(boxes []*Box, typ string) *Box {
		for _, b := range boxes {
			if b.Typ == typ {
				return b
			}
		}
		return nil
	}
	walkBoxes := func(boxes []*Box, fn func(b *Box)) {
		for _, b := range boxes {
			fn(b)
			if b.Children != nil {
				walkBoxes(b.Children, fn)
			}
		}
	}

	var stbls []*Box
	walkBoxes(top, func(b *Box) {
		if b.Typ == "stbl" {
			stbls = append(stbls, b)
		}
	})

	type trackInfo struct {
		sizes []int
		offs  []int
		ivs   [][]byte
	}
	var trackInfos []trackInfo

	for _, stbl := range stbls {
		stsz := getBox(stbl.Children, "stsz")
		stco := getBox(stbl.Children, "stco")
		stsc := getBox(stbl.Children, "stsc")
		senc := getBox(stbl.Children, "senc")
		if stsz == nil || stco == nil || stsc == nil {
			continue
		}

		ss := binary.BigEndian.Uint32(data[stsz.Off+12:])
		n := binary.BigEndian.Uint32(data[stsz.Off+16:])
		var sizes []int
		if ss == 0 {
			sizes = make([]int, n)
			for i := uint32(0); i < n; i++ {
				sizes[i] = int(binary.BigEndian.Uint32(data[stsz.Off+20+int(i)*4:]))
			}
		} else {
			sizes = make([]int, n)
			for i := range sizes {
				sizes[i] = int(ss)
			}
		}

		nc := binary.BigEndian.Uint32(data[stco.Off+12:])
		chunkOffs := make([]int, nc)
		for i := uint32(0); i < nc; i++ {
			chunkOffs[i] = int(binary.BigEndian.Uint32(data[stco.Off+16+int(i)*4:]))
		}

		ns := binary.BigEndian.Uint32(data[stsc.Off+12:])
		type stscRow struct{ firstChunk, samplesPerChunk, sampleDescIndex uint32 }
		stscTab := make([]stscRow, ns)
		for i := uint32(0); i < ns; i++ {
			stscTab[i] = stscRow{
				binary.BigEndian.Uint32(data[stsc.Off+16+int(i)*12:]),
				binary.BigEndian.Uint32(data[stsc.Off+20+int(i)*12:]),
				binary.BigEndian.Uint32(data[stsc.Off+24+int(i)*12:]),
			}
		}

		var ivs [][]byte
		if senc != nil {
			sc := binary.BigEndian.Uint32(data[senc.Off+12:])
			ivs = make([][]byte, sc)
			for i := uint32(0); i < sc; i++ {
				ivs[i] = make([]byte, 8)
				copy(ivs[i], data[senc.Off+16+int(i)*8:senc.Off+24+int(i)*8])
			}
		}

		chunkSpc := make(map[int]int)
		for i := 0; i < len(stscTab); i++ {
			fc := int(stscTab[i].firstChunk)
			spc := int(stscTab[i].samplesPerChunk)
			nxt := nc + 1
			if i+1 < len(stscTab) {
				nxt = int(stscTab[i+1].firstChunk)
			}
			for ci := fc - 1; ci < nxt-1; ci++ {
				chunkSpc[ci] = spc
			}
		}

		var sampleOffs []int
		si := 0
		for ci := 0; ci < int(nc); ci++ {
			off := chunkOffs[ci]
			spc := chunkSpc[ci]
			if spc == 0 {
				spc = 1
			}
			for s := 0; s < spc; s++ {
				if si >= int(n) {
					break
				}
				sampleOffs = append(sampleOffs, off)
				off += sizes[si]
				si++
			}
		}

		trackInfos = append(trackInfos, trackInfo{sizes: sizes, offs: sampleOffs, ivs: ivs})
	}

	for _, ti := range trackInfos {
		for i := 0; i < len(ti.offs); i++ {
			off := ti.offs[i]
			sz := ti.sizes[i]
			if off+sz > total {
				continue
			}
			if i < len(ti.ivs) {
				nonce := ti.ivs[i][:8]
				cipher := data[off : off+sz]
				plain := DecryptSample(key, nonce, cipher)
				copy(data[off:], plain)
			}
		}
	}

	newMoov := rebuildMoov(data, moov.Off, moov.Size, top)
	if newMoov == nil {
		return nil, fmt.Errorf("decryptMp4Buffer: rebuildMoov failed")
	}

	var out [][]byte
	off := 0
	for off+8 <= total {
		size := binary.BigEndian.Uint32(data[off:])
		typ := string(data[off+4 : off+8])
		hdr := 8
		if size == 1 {
			if off+16 > total {
				break
			}
			size = binary.BigEndian.Uint64(data[off+8:])
			hdr = 16
		} else if size == 0 {
			size = uint32(total - off)
		}
		if int(size) < hdr || off+int(size) > total {
			break
		}
		if typ == "moov" {
			out = append(out, newMoov)
		} else {
			out = append(out, data[off:off+int(size)])
		}
		off += int(size)
	}
	result := bytes.Join(out, nil)
	_ = io.Discard
	return result, nil
}
