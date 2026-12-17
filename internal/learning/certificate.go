package learning

import (
	"bytes"
	"fmt"
	"html/template"
	"time"
)

type certificateTemplateData struct {
	StudentName      string
	CourseTitle      string
	EditionName      string
	CompletionDateES string
	VerificationCode string
}

var certHTMLTemplate = template.Must(template.New("certificate").Parse(`<!DOCTYPE html>
<html lang="es">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Certificado de Finalización · {{.StudentName}}</title>
  <style>
    body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #F8FAFC; color: #0F172A; margin: 0; padding: 32px; }
    .card { max-width: 760px; margin: 0 auto; background: #FFFFFF; border: 2px solid #2563EB; border-radius: 16px; padding: 48px; }
    .brand { color: #2563EB; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; font-size: 13px; }
    h1 { font-size: 28px; margin: 12px 0 24px; color: #0F172A; }
    .recipient { font-size: 26px; font-weight: 700; color: #0D9488; margin: 16px 0; }
    .course { font-size: 20px; font-weight: 600; margin: 12px 0 4px; }
    .meta { color: #475569; font-size: 14px; margin: 6px 0; }
    .code { margin-top: 28px; padding-top: 16px; border-top: 1px solid #E2E8F0; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 13px; color: #334155; }
  </style>
</head>
<body>
  <main class="card">
    <div class="brand">Factory Campus · DevExpert</div>
    <h1>Certificado de Finalización</h1>
    <p class="meta">Se certifica que</p>
    <p class="recipient">{{.StudentName}}</p>
    <p class="meta">ha completado satisfactoriamente el 100 % de las lecciones del programa formativo:</p>
    <p class="course">{{.CourseTitle}}</p>
    <p class="meta">{{.EditionName}} · Fecha de finalización: {{.CompletionDateES}}</p>
    <div class="code">Código verificable: {{.VerificationCode}}</div>
  </main>
</body>
</html>
`))

// RenderCertificate renders a UTF-8 HTML or plain-text completion certificate.
func RenderCertificate(e EnrollmentSummary, format string) (*CertificatePayload, error) {
	if format == "" {
		format = "html"
	}
	if format != "html" && format != "text" {
		return nil, &ValidationError{Message: "El parámetro format debe ser html o text."}
	}

	completedAt := e.EnrolledAt
	if e.CompletedAt != nil {
		completedAt = *e.CompletedAt
	}
	data := certificateTemplateData{
		StudentName:      e.StudentName,
		CourseTitle:      e.CourseTitle,
		EditionName:      e.EditionName,
		CompletionDateES: formatDateES(completedAt),
		VerificationCode: "FC-CERT-" + e.ID,
	}

	if format == "text" {
		body := fmt.Sprintf(
			"============================================================\n"+
				"FACTORY CAMPUS · CERTIFICADO DE FINALIZACIÓN\n"+
				"============================================================\n"+
				"Estudiante: %s\n"+
				"Curso:      %s\n"+
				"Edición:    %s\n"+
				"Completado: %s\n"+
				"Código:     %s\n"+
				"============================================================\n",
			data.StudentName,
			data.CourseTitle,
			data.EditionName,
			data.CompletionDateES,
			data.VerificationCode,
		)
		return &CertificatePayload{
			ContentType: "text/plain; charset=utf-8",
			Filename:    fmt.Sprintf("certificado-%s.txt", e.ID),
			Body:        body,
		}, nil
	}

	var buf bytes.Buffer
	if err := certHTMLTemplate.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render certificate html: %w", err)
	}
	return &CertificatePayload{
		ContentType: "text/html; charset=utf-8",
		Filename:    fmt.Sprintf("certificado-%s.html", e.ID),
		Body:        buf.String(),
	}, nil
}

func formatDateES(t time.Time) string {
	months := [...]string{
		"", "enero", "febrero", "marzo", "abril", "mayo", "junio",
		"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
	}
	u := t.UTC()
	return fmt.Sprintf("%d de %s de %d", u.Day(), months[int(u.Month())], u.Year())
}
