package notes

import (
	_ "embed"
	"errors"
	"maps"
	"unicode/utf8"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
)

//go:embed templates/solicitud.docx
var requestTemplate string

//go:embed templates/invitacion.docx
var invitationTemplate string

//go:embed templates/informe.docx
var reportTemplate string

type Catalog []struct{ ID, Name, Document string }

type FieldTooLong struct{ Field string }

func (*FieldTooLong) Error() string { return "field_too_long" }

var genericTemplates = Catalog{
	{"solicitud", "Solicitud", requestTemplate},
	{"invitacion", "Invitación", invitationTemplate},
	{"informe", "Informe", reportTemplate},
}

var ErrTemplateNotFound = errors.New("notes: template not found")

type Template struct {
	Own                      bool
	ID, Name                 string
	SystemFields, FreeFields []string
}

func Templates(fields Fields) ([]Template, error) {
	return genericTemplates.List(fields)
}

func (c Catalog) List(fields Fields) ([]Template, error) {
	result := make([]Template, 0, len(c))
	for _, item := range c {
		names, err := docx.FieldNames([]byte(item.Document))
		if err != nil {
			return nil, err
		}
		system, free := fields.Classify(names)
		result = append(result, Template{ID: item.ID, Name: item.Name, SystemFields: system, FreeFields: free})
	}
	return result, nil
}

func Render(templateID string, fields Fields) ([]byte, error) {
	return genericTemplates.Render(templateID, fields, nil)
}

func (c Catalog) Render(templateID string, fields Fields, values map[string]string) ([]byte, error) {
	for _, item := range c {
		if item.ID != templateID {
			continue
		}
		document := []byte(item.Document)
		merged, err := templateFields(document, fields, values)
		if err != nil {
			return nil, err
		}
		return docx.Fill(document, merged, nil)
	}
	return nil, ErrTemplateNotFound
}

func templateFields(document []byte, fields Fields, values map[string]string) (Fields, error) {
	if len(values) == 0 {
		return fields, nil
	}
	names, err := docx.FieldNames(document)
	if err != nil {
		return nil, err
	}
	_, free := fields.Classify(names)
	merged := make(Fields, len(fields)+len(free))
	maps.Copy(merged, fields)
	for _, name := range free {
		if utf8.RuneCountInString(values[name]) > 2000 {
			return nil, &FieldTooLong{Field: name}
		}
		merged[name] = values[name]
	}
	return merged, nil
}

func renderOwnTemplate(document []byte, fields Fields, values map[string]string) ([]byte, error) {
	merged, err := templateFields(document, fields, values)
	if err != nil {
		return nil, err
	}
	return docx.FillNote(document, merged)
}
