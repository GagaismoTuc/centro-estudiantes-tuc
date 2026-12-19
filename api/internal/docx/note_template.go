package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"strings"
)

var ErrUnsupportedDocument = errors.New("unsupported_media_type")
var ErrNoteRepeats = errors.New("note_template_repeats")

// #173: Notes supply no row data, so even a closed repeat would silently drop content.
func ValidateNoteTemplate(template []byte) error {
	if err := Validate(template); err != nil {
		if errors.Is(err, zip.ErrFormat) {
			return ErrUnsupportedDocument
		}
		return err
	}
	archive, err := openArchive(template)
	if err != nil {
		return err
	}
	for _, file := range archive.File {
		r, err := file.Open()
		if err != nil {
			return err
		}
		if isStory(file.Name) {
			err = checkNoteStory(r)
		} else {
			// #173: Fill reads every part, so verify binary checksums before replacing a usable template.
			_, err = io.Copy(io.Discard, r)
		}
		closeErr := r.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return checkWordPackage(archive)
}

func checkWordPackage(archive *zip.Reader) error {
	seen := make(map[string]bool)
	for _, part := range archive.File {
		name := strings.ToLower(part.Name)
		if !fs.ValidPath(strings.TrimSuffix(name, "/")) || strings.Contains(name, "\\") ||
			seen[name] || strings.HasSuffix(name, "/vbaproject.bin") {
			return ErrUnsupportedDocument
		}
		seen[name] = true
	}
	manifest, err := archive.Open("[Content_Types].xml")
	if err != nil {
		return ErrUnsupportedDocument
	}
	defer manifest.Close()
	const wordType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	var types struct {
		XMLName xml.Name `xml:"http://schemas.openxmlformats.org/package/2006/content-types Types"`
		Parts   []struct {
			XMLName xml.Name
			Name    string `xml:"PartName,attr"`
			Type    string `xml:"ContentType,attr"`
		} `xml:",any"`
	}
	if err := xml.NewDecoder(manifest).Decode(&types); err != nil {
		return ErrUnsupportedDocument
	}
	found := false
	for _, part := range types.Parts {
		if strings.Contains(strings.ToLower(part.Type), "macroenabled") || strings.EqualFold(part.Type, "application/vnd.ms-office.vbaProject") {
			return ErrUnsupportedDocument
		}
		if part.XMLName.Local == "Override" && part.XMLName.Space == types.XMLName.Space &&
			part.Name == "/word/document.xml" && part.Type == wordType {
			found = true
		}
	}
	if !found {
		return ErrUnsupportedDocument
	}
	main, err := archive.Open("word/document.xml")
	if err != nil {
		return ErrUnsupportedDocument
	}
	defer main.Close()
	var document struct {
		XMLName xml.Name  `xml:"http://schemas.openxmlformats.org/wordprocessingml/2006/main document"`
		Body    *struct{} `xml:"http://schemas.openxmlformats.org/wordprocessingml/2006/main body"`
	}
	if err := xml.NewDecoder(main).Decode(&document); err != nil || document.Body == nil {
		return ErrUnsupportedDocument
	}
	return nil
}

// #173: Word can split one marker across runs or cells, so validate the whole row.
func checkNoteStory(r io.Reader) error {
	story, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	decoder := xml.NewDecoder(bytes.NewReader(story))
	var text strings.Builder
	var rowDepth int
	var inText, inParagraph bool
	for {
		start := decoder.InputOffset()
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
			// #173: Fill reparses non-overlapping paragraph fragments with only the w prefix bound.
			switch v.Name.Local {
			case "p", "r", "t":
				if !bytes.HasPrefix(story[start:], []byte("<w:")) {
					return errors.New("unsupported Word paragraph prefix")
				}
			}
			switch v.Name.Local {
			case "p":
				if inParagraph {
					return errors.New("nested Word paragraph")
				}
				inParagraph = true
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
				inParagraph = false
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
