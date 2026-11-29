package docx

import "errors"

var ErrArchiveLimit = errors.New("docx_archive_limit")
var ErrUnsafeTemplate = errors.New("docx_unsafe_template")

func Validate(template []byte) error { return nil }