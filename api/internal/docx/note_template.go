package docx

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

var ErrNoteRepeats = errors.New("note_template_repeats")

// ValidateNoteTemplate rejects repetitions even when closed: Notes have no row
// data, so the report filler would silently drop the entire row or paragraph.
func ValidateNoteTemplate(template []byte) error {
	if err := Validate(template); err != nil {
		return err
	}
	archive, err := openArchive(template)
	if err != nil {
		return err
	}
	for _, file := range archive.File {
		if !isStory(file.Name) {
			continue
		}
		r, err := file.Open()
		if err != nil {
			return err
		}
		err = checkNoteStory(r)
		closeErr := r.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// Word may split a marker across runs or cells. Scan once per outer row or
// standalone paragraph, without expanding or rewriting the uploaded document.
func checkNoteStory(r io.Reader) error {
	decoder := xml.NewDecoder(r)
	var text strings.Builder
	var rowDepth int
	var inText bool
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch v := token.(type) {
		case xml.StartElement:
			if v.Name.Space != wordNamespace {
				continue
			}
			switch v.Name.Local {
			case "tr":
				rowDepth++
			case "t":
				inText = true
			}
		case xml.CharData:
			if inText {
				text.Write(v)
			}
		case xml.EndElement:
			if v.Name.Space != wordNamespace {
				continue
			}
			switch v.Name.Local {
			case "t":
				inText = false
			case "tr":
				rowDepth--
			case "p":
			default:
				continue
			}
			if rowDepth == 0 && v.Name.Local != "t" {
				for _, match := range fieldPattern.FindAllStringSubmatch(text.String(), -1) {
					if strings.HasPrefix(match[1], "#") || strings.HasPrefix(match[1], "/") {
						return ErrNoteRepeats
					}
				}
				text.Reset()
			}
		}
	}
}
