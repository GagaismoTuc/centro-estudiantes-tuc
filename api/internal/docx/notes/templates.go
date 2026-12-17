package notes

import (
	_ "embed"
	"errors"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
)

//go:embed templates/solicitud.docx
var requestTemplate string

//go:embed templates/invitacion.docx
var invitationTemplate string

//go:embed templates/informe.docx
var reportTemplate string

var genericTemplates = [...]struct{ id, name, document string }{
	{"solicitud", "Solicitud", requestTemplate},
	{"invitacion", "Invitación", invitationTemplate},
	{"informe", "Informe", reportTemplate},
}

var ErrTemplateNotFound = errors.New("notes: template not found")

type Template struct {
	ID, Name                 string
	SystemFields, FreeFields []string
}

func Templates(fields Fields) ([]Template, error) {
	result := make([]Template, 0, len(genericTemplates))
	for _, item := range genericTemplates {
		names, err := docx.FieldNames([]byte(item.document))
		if err != nil {
			return nil, err
		}
		system, free := fields.Classify(names)
		result = append(result, Template{ID: item.id, Name: item.name, SystemFields: system, FreeFields: free})
	}
	return result, nil
}

func Render(templateID string, fields Fields) ([]byte, error) {
	for _, item := range genericTemplates {
		if item.id == templateID {
			return docx.Fill([]byte(item.document), fields, nil)
		}
	}
	return nil, ErrTemplateNotFound
}
