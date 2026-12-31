package ast

import (
	"errors"
	"fmt"
	"strings"

	"yur4uwe/pac/pkg/tokenizer"
)

var (
	ErrUnclosedBlock         = errors.New("unclosed block")
	ErrMissingIdentifier     = errors.New("expected identifier")
	ErrIncompletePackagePath = errors.New("incomplete qualified package path")
	ErrMissingTarget         = errors.New("expected relationship target")
	ErrMalformedArrow        = errors.New("malformed relationship arrow")
)

//go:generate enumer -type=Severity -json -transform=lower -trimprefix=Severity
type Severity int

const (
	SeverityError Severity = iota
	SeverityWarning
	SeverityInfo
	SeverityHint
)

type Diagnostic struct {
	ID       int                  `json:"id"`
	Severity Severity             `json:"severity"`
	Message  string               `json:"message"`
	Span     tokenizer.SourceSpan `json:"span"`
	Err      error                `json:"-"`
	Node     Node                 `json:"-"`
}

func (d *Diagnostic) Error() string {
	return d.Message
}

func (d *Diagnostic) Unwrap() error {
	return d.Err
}

type DiagnosticList []*Diagnostic

func (dl DiagnosticList) Error() string {
	switch len(dl) {
	case 0:
		return "no errors"
	case 1:
		return dl[0].Error()
	default:
		var sb strings.Builder
		for _, e := range dl {
			fmt.Fprintln(&sb, e.Error())
		}
		return sb.String()
	}
}

func (dl *DiagnosticList) RecordDiagnostic(diag *Diagnostic) *Diagnostic {
	if dl == nil {
		return diag
	}
	diag.ID = len(*dl)
	*dl = append(*dl, diag)
	return diag
}

func (dl *DiagnosticList) RecordError(err error, span tokenizer.SourceSpan, node Node) *Diagnostic {
	return dl.RecordDiagnostic(&Diagnostic{
		Severity: SeverityError,
		Message:  err.Error(),
		Span:     span,
		Err:      err,
		Node:     node,
	})
}

func (dl *DiagnosticList) RecordInfo(err error, span tokenizer.SourceSpan, node Node) *Diagnostic {
	return dl.RecordDiagnostic(&Diagnostic{
		Severity: SeverityInfo,
		Message:  err.Error(),
		Span:     span,
		Err:      err,
		Node:     node,
	})
}

func (dl *DiagnosticList) RecordMessage(sev Severity, err error, span tokenizer.SourceSpan, node Node) *Diagnostic {
	return dl.RecordDiagnostic(&Diagnostic{
		Severity: sev,
		Message:  err.Error(),
		Span:     span,
		Err:      err,
		Node:     node,
	})
}
