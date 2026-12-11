package images

import (
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

// Edition is one image inside install.wim / install.esd.
type Edition struct {
	Index     int      `json:"index"`
	Name      string   `json:"name"`
	EditionID string   `json:"editionId"`
	Arch      string   `json:"arch"`
	Build     string   `json:"build"`
	Languages []string `json:"languages"`
	Default   string   `json:"defaultLanguage"`
}

type wimXML struct {
	Images []struct {
		Index   int    `xml:"INDEX,attr"`
		Name    string `xml:"NAME"`
		Windows struct {
			Arch      int    `xml:"ARCH"`
			EditionID string `xml:"EDITIONID"`
			Languages struct {
				Language []string `xml:"LANGUAGE"`
				Default  string   `xml:"DEFAULT"`
			} `xml:"LANGUAGES"`
			Version struct {
				Major   int `xml:"MAJOR"`
				Minor   int `xml:"MINOR"`
				Build   int `xml:"BUILD"`
				SPBuild int `xml:"SPBUILD"`
			} `xml:"VERSION"`
		} `xml:"WINDOWS"`
	} `xml:"IMAGE"`
}

func archName(a int) string {
	switch a {
	case 0:
		return "x86"
	case 9:
		return "x64"
	case 12:
		return "arm64"
	}
	return fmt.Sprintf("arch %d", a)
}

// ReadEditions parses the XML resource in a WIM or ESD header.
func ReadEditions(path string) ([]Edition, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	hdr := make([]byte, 208)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return nil, fmt.Errorf("read WIM header: %w", err)
	}
	if string(hdr[:8]) != "MSWIM\x00\x00\x00" {
		return nil, errors.New("not a WIM file")
	}
	// Resource header of the XML data at offset 72: 7 bytes size, 1 byte
	// flags, 8 bytes offset, 8 bytes original size. The XML is stored uncompressed.
	rh := hdr[72:96]
	size := int64(binary.LittleEndian.Uint64(append(append([]byte{}, rh[:7]...), 0)))
	off := int64(binary.LittleEndian.Uint64(rh[8:16]))
	if size <= 2 || size > 16<<20 {
		return nil, fmt.Errorf("unexpected WIM XML size %d", size)
	}
	raw := make([]byte, size)
	if _, err := f.ReadAt(raw, off); err != nil {
		return nil, fmt.Errorf("read WIM XML: %w", err)
	}
	if raw[0] == 0xFF && raw[1] == 0xFE {
		raw = raw[2:]
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	text := string(utf16.Decode(u))
	var w wimXML
	if err := xml.NewDecoder(strings.NewReader(text)).Decode(&w); err != nil {
		return nil, fmt.Errorf("parse WIM XML: %w", err)
	}
	var out []Edition
	for _, im := range w.Images {
		v := im.Windows.Version
		out = append(out, Edition{
			Index: im.Index, Name: im.Name, EditionID: im.Windows.EditionID,
			Arch: archName(im.Windows.Arch), Build: fmt.Sprintf("%d.%d.%d.%d", v.Major, v.Minor, v.Build, v.SPBuild),
			Languages: im.Windows.Languages.Language, Default: im.Windows.Languages.Default,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("no images found in WIM")
	}
	return out, nil
}
