package docx

import (
	"bytes"
	"encoding/xml"
)

// #173: Bound repeated substitutions before expanding them, then check the actual XML and package overhead.
func FillNote(template []byte, fields map[string]string) ([]byte, error) {
	archive, err := openArchive(template)
	if err != nil {
		return nil, err
	}
	remaining := maxUncompressedSize
	sizes := make(map[string]int)
	for _, part := range archive.File {
		if !isStory(part.Name) {
			remaining -= int(part.UncompressedSize64)
			if remaining < 0 {
				return nil, ErrArchiveLimit
			}
			continue
		}
		data, err := readPart(part)
		if err != nil {
			return nil, err
		}
		paragraphs, err := elements(data, "p")
		if err != nil {
			return nil, err
		}
		for _, p := range paragraphs {
			spans, err := textSpans(wrap(data[p.start:p.end]))
			if err != nil {
				return nil, err
			}
			text, matches := paragraphFields(spans)
			for _, match := range matches {
				name := text[match[2]:match[3]]
				size, ok := sizes[name]
				if !ok {
					var escaped bytes.Buffer
					if err := xml.EscapeText(&escaped, []byte(fields[name])); err != nil {
						return nil, err
					}
					size = escaped.Len()
					sizes[name] = size
				}
				remaining -= size
				if remaining < 0 {
					return nil, ErrArchiveLimit
				}
			}
		}
	}
	data, err := Fill(template, fields, nil)
	if err != nil {
		return nil, err
	}
	if _, err := openArchive(data); err != nil {
		return nil, err
	}
	return data, nil
}
