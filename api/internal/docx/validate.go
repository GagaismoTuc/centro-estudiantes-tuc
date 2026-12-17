package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
)

const maxUncompressedSize = 16 * 1024 * 1024
const maxEntries = 1024

var ErrArchiveLimit = errors.New("docx_archive_limit")
var ErrUnsafeTemplate = errors.New("docx_unsafe_template")
var includeField = regexp.MustCompile(`(?i)(?:^|\s)(?:INCLUDEPICTURE|INCLUDETEXT|INCLUDE)(?:\s|"|$)`)

func openArchive(template []byte) (*zip.Reader, error) {
	archive, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		return nil, err
	}
	if len(archive.File) > maxEntries {
		return nil, ErrArchiveLimit
	}
	var total uint64
	for _, file := range archive.File {
		if file.UncompressedSize64 > maxUncompressedSize-total {
			return nil, ErrArchiveLimit
		}
		total += file.UncompressedSize64
	}
	return archive, nil
}

func Validate(template []byte) error {
	archive, err := openArchive(template)
	if err != nil {
		return err
	}
	var types struct {
		Defaults []struct {
			Extension string `xml:"Extension,attr"`
			Type      string `xml:"ContentType,attr"`
		} `xml:"Default"`
		Overrides []struct {
			Part string `xml:"PartName,attr"`
			Type string `xml:"ContentType,attr"`
		} `xml:"Override"`
	}
	for _, file := range archive.File {
		if file.Name != "[Content_Types].xml" {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return err
		}
		err = xml.NewDecoder(reader).Decode(&types)
		closeErr := reader.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	defaults := make(map[string]string)
	overrides := make(map[string]string)
	for _, d := range types.Defaults {
		defaults[strings.ToLower(d.Extension)] = strings.ToLower(d.Type)
	}
	for _, o := range types.Overrides {
		name := strings.ToLower(strings.TrimPrefix(o.Part, "/"))
		contentType := strings.ToLower(o.Type)
		if previous, ok := overrides[name]; ok && previous != contentType {
			return ErrUnsafeTemplate
		}
		overrides[name] = contentType
	}
	for _, file := range archive.File {
		name := strings.ToLower(file.Name)
		contentType := overrides[name]
		if contentType == "" {
			if i := strings.LastIndexByte(name, '.'); i >= 0 {
				contentType = defaults[name[i+1:]]
			}
		}
		isXML := contentType == "application/xml" || contentType == "text/xml" || strings.HasSuffix(contentType, "+xml")
		if !isXML && !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".rels") {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(reader)
		closeErr := reader.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		decoder := xml.NewDecoder(bytes.NewReader(data))
		var instructions strings.Builder
		inInstruction := false
		for {
			token, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			switch v := token.(type) {
			case xml.StartElement:
				if v.Name.Local == "Relationship" {
					for _, a := range v.Attr {
						if a.Name.Local == "TargetMode" && strings.EqualFold(strings.TrimSpace(a.Value), "External") {
							return ErrUnsafeTemplate
						}
					}
				}
				if v.Name.Local == "instrText" {
					inInstruction = true
				}
				if v.Name.Local == "fldChar" {
					if includeField.MatchString(instructions.String()) {
						return ErrUnsafeTemplate
					}
					instructions.Reset()
				}
				if v.Name.Local == "fldSimple" {
					for _, a := range v.Attr {
						if a.Name.Local == "instr" && includeField.MatchString(a.Value) {
							return ErrUnsafeTemplate
						}
					}
				}
			case xml.CharData:
				if inInstruction {
					instructions.Write(v)
				}
			case xml.EndElement:
				if v.Name.Local == "instrText" {
					inInstruction = false
				}
			}
		}
		if includeField.MatchString(instructions.String()) {
			return ErrUnsafeTemplate
		}
	}
	return nil
}
