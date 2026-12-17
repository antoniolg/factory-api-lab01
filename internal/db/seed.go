package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/devexpert-io/factory-api/internal/legacy/invoicing"
	"golang.org/x/crypto/bcrypt"
)

const DemoPassword = "DemoCampus2027!"

// SeedOptions customizes seeding behavior (e.g. lower bcrypt cost in unit tests).
type SeedOptions struct {
	BcryptCost int
}

// Seed populates the deterministic synthetic Día 0 dataset idempotently.
func Seed(ctx context.Context, conn *sql.DB, opts SeedOptions) error {
	cost := opts.BcryptCost
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Users (5 synthetic accounts)
	type seedUser struct {
		id       string
		email    string
		fullName string
		role     string
		initials string
		created  string
	}
	users := []seedUser{
		{"usr_student_ana", "ana.test@example.com", "Ana García López", "student", "AG", "2027-01-10T09:00:00Z"},
		{"usr_instructor_nino", "nino.test@example.com", "Nino Ruano Martín", "instructor", "NR", "2026-09-01T08:00:00Z"},
		{"usr_admin_campus", "admin@factory-campus.example", "Elena Vidal Ruiz", "admin", "EV", "2026-09-01T08:00:00Z"},
		{"usr_student_sofia", "sofia.nunez@example.com", "Sofía Núñez Álvarez", "student", "SN", "2026-09-15T11:30:00Z"},
		{"usr_instructor_carlos", "carlos.vega@example.com", "Carlos Vega Prieto", "instructor", "CV", "2026-09-01T08:00:00Z"},
	}

	for _, u := range users {
		var exists string
		err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = ?`, u.id).Scan(&exists)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return fmt.Errorf("check user %s: %w", u.id, err)
		}
		hashBytes, err := bcrypt.GenerateFromPassword([]byte(DemoPassword), cost)
		if err != nil {
			return fmt.Errorf("hash demo password for %s: %w", u.id, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO users (
				id, email, password_hash, full_name, role, avatar_initials, is_active, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)
		`, u.id, u.email, string(hashBytes), u.fullName, u.role, u.initials, u.created, u.created); err != nil {
			return fmt.Errorf("insert user %s: %w", u.id, err)
		}
	}

	// 2. Courses (6), Modules (18), Lessons (54)
	catalogCreated := "2026-09-10T10:00:00Z"
	for _, c := range demoCourses() {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO courses (
				id, slug, title, subtitle, description, level, category,
				instructor_id, price_cents, currency, duration_hours, cover_accent,
				published, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'EUR', ?, ?, ?, ?, ?)
		`, c.ID, c.Slug, c.Title, c.Subtitle, c.Description, c.Level, c.Category,
			c.InstructorID, c.PriceCents, c.DurationHours, c.CoverAccent,
			c.Published, catalogCreated, catalogCreated); err != nil {
			return fmt.Errorf("insert course %s: %w", c.ID, err)
		}

		for _, m := range c.Modules {
			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO course_modules (id, course_id, title, description, order_index)
				VALUES (?, ?, ?, ?, ?)
			`, m.ID, c.ID, m.Title, m.Description, m.OrderIndex); err != nil {
				return fmt.Errorf("insert module %s: %w", m.ID, err)
			}

			for _, l := range m.Lessons {
				if _, err := tx.ExecContext(ctx, `
					INSERT OR IGNORE INTO lessons (
						id, module_id, course_id, title, content_markdown,
						duration_minutes, order_index, is_preview, created_at
					) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
				`, l.ID, m.ID, c.ID, l.Title, l.ContentMarkdown,
					l.DurationMinutes, l.OrderIndex, l.IsPreview, catalogCreated); err != nil {
					return fmt.Errorf("insert lesson %s: %w", l.ID, err)
				}
			}
		}
	}

	// 3. Editions (8)
	for _, ed := range demoEditions() {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO editions (
				id, course_id, code, name, start_date, end_date,
				capacity, enrolled_count, status, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, ed.ID, ed.CourseID, ed.Code, ed.Name, ed.StartDate, ed.EndDate,
			ed.Capacity, ed.EnrolledCount, ed.Status, catalogCreated); err != nil {
			return fmt.Errorf("insert edition %s: %w", ed.ID, err)
		}
	}

	// 4. Coupons (4)
	type seedCoupon struct {
		id            string
		code          string
		description   string
		discountType  string
		discountValue int64
		minOrderCents int64
		maxUses       int
		currentUses   int
		active        int
		expiresAt     string
	}
	coupons := []seedCoupon{
		{"cpn_campus20", "CAMPUS20", "20% de descuento para comunidad y exalumnos", "percentage", 20, 20000, 100, 2, 1, "2027-12-31T23:59:59Z"},
		{"cpn_bienvenida50", "BIENVENIDA50", "50,00 € de descuento de bienvenida en tu primera formación", "fixed_cents", 5000, 30000, 50, 1, 1, "2027-12-31T23:59:59Z"},
		{"cpn_expirado", "VERANO2025", "Promoción de verano 2025 (caducada)", "percentage", 30, 0, 50, 12, 1, "2025-09-01T00:00:00Z"},
		{"cpn_agotado", "LANZAMIENTO10", "Cupón limitado de lanzamiento (agotado)", "percentage", 10, 0, 5, 5, 1, "2027-12-31T23:59:59Z"},
	}
	for _, cp := range coupons {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO coupons (
				id, code, description, discount_type, discount_value,
				min_order_cents, max_uses, current_uses, active, expires_at, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, cp.id, cp.code, cp.description, cp.discountType, cp.discountValue,
			cp.minOrderCents, cp.maxUses, cp.currentUses, cp.active, cp.expiresAt, catalogCreated, catalogCreated); err != nil {
			return fmt.Errorf("insert coupon %s: %w", cp.id, err)
		}
	}

	// 5. Orders (4)
	strPtr := func(s string) *string { return &s }
	type seedOrder struct {
		id               string
		orderNumber      string
		userID           string
		courseID         string
		editionID        string
		couponID         *string
		couponCode       *string
		paymentPlan      string
		subtotalCents    int64
		discountCents    int64
		surchargeCents   int64
		totalCents       int64
		paidCents        int64
		refundedCents    int64
		status           string
		paymentReference *string
		refundReason     *string
		refundedAt       *string
		createdAt        string
		updatedAt        string
	}
	orders := []seedOrder{
		{
			id: "ord_001", orderNumber: "FC-ORD-2027-0001", userID: "usr_student_ana",
			courseID: "crs_go_backend", editionID: "ed_go_2027_q1",
			paymentPlan: "single", subtotalCents: 49900, discountCents: 0, surchargeCents: 0,
			totalCents: 49900, paidCents: 49900, refundedCents: 0, status: "paid",
			paymentReference: strPtr("pay_sim_001_1"),
			createdAt:        "2027-02-10T10:15:00Z", updatedAt: "2027-02-10T10:15:00Z",
		},
		{
			id: "ord_002", orderNumber: "FC-ORD-2027-0002", userID: "usr_student_ana",
			courseID: "crs_testing_ci", editionID: "ed_testing_2027_q1",
			couponID: strPtr("cpn_campus20"), couponCode: strPtr("CAMPUS20"),
			paymentPlan: "installments_3", subtotalCents: 59900, discountCents: 11980, surchargeCents: 2396,
			totalCents: 50316, paidCents: 33544, refundedCents: 0, status: "partially_paid",
			paymentReference: strPtr("pay_sim_002_1"),
			createdAt:        "2027-02-01T09:30:00Z", updatedAt: "2027-03-03T09:35:00Z",
		},
		{
			id: "ord_003", orderNumber: "FC-ORD-2027-0003", userID: "usr_student_ana",
			courseID: "crs_flutter_pro", editionID: "ed_flutter_2027_q1",
			couponID: strPtr("cpn_bienvenida50"), couponCode: strPtr("BIENVENIDA50"),
			paymentPlan: "single", subtotalCents: 49900, discountCents: 5000, surchargeCents: 0,
			totalCents: 44900, paidCents: 44900, refundedCents: 44900, status: "refunded",
			paymentReference: strPtr("pay_sim_003_1"),
			refundReason:     strPtr("Desistimiento dentro del plazo de 14 días"),
			refundedAt:       strPtr("2027-02-14T16:20:00Z"),
			createdAt:        "2027-02-12T12:00:00Z", updatedAt: "2027-02-14T16:20:00Z",
		},
		{
			id: "ord_004", orderNumber: "FC-ORD-2026-0004", userID: "usr_student_sofia",
			courseID: "crs_sql_perf", editionID: "ed_sql_2026_q4",
			couponID: strPtr("cpn_campus20"), couponCode: strPtr("CAMPUS20"),
			paymentPlan: "single", subtotalCents: 29900, discountCents: 5980, surchargeCents: 0,
			totalCents: 23920, paidCents: 23920, refundedCents: 0, status: "paid",
			paymentReference: strPtr("pay_sim_004_1"),
			createdAt:        "2026-10-01T08:45:00Z", updatedAt: "2026-10-01T08:45:00Z",
		},
	}
	for _, o := range orders {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO orders (
				id, order_number, user_id, course_id, edition_id, coupon_id, coupon_code,
				payment_plan, subtotal_cents, discount_cents, surcharge_cents,
				total_cents, paid_cents, refunded_cents, currency, status,
				payment_reference, refund_reason, refunded_at, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'EUR', ?, ?, ?, ?, ?, ?)
		`, o.id, o.orderNumber, o.userID, o.courseID, o.editionID, o.couponID, o.couponCode,
			o.paymentPlan, o.subtotalCents, o.discountCents, o.surchargeCents,
			o.totalCents, o.paidCents, o.refundedCents, o.status,
			o.paymentReference, o.refundReason, o.refundedAt, o.createdAt, o.updatedAt); err != nil {
			return fmt.Errorf("insert order %s: %w", o.id, err)
		}
	}

	// 6. Payment installments (6)
	type seedInstallment struct {
		id               string
		orderID          string
		num              int
		amountCents      int64
		dueDate          string
		status           string
		paidAt           *string
		paymentReference *string
	}
	installments := []seedInstallment{
		{"inst_001_1", "ord_001", 1, 49900, "2027-02-10", "paid", strPtr("2027-02-10T10:15:00Z"), strPtr("pay_sim_001_1")},
		{"inst_002_1", "ord_002", 1, 16772, "2027-02-01", "paid", strPtr("2027-02-01T09:30:00Z"), strPtr("pay_sim_002_1")},
		{"inst_002_2", "ord_002", 2, 16772, "2027-03-03", "paid", strPtr("2027-03-03T09:35:00Z"), strPtr("pay_sim_002_2")},
		{"inst_002_3", "ord_002", 3, 16772, "2027-04-02", "scheduled", nil, nil},
		{"inst_003_1", "ord_003", 1, 44900, "2027-02-12", "refunded", strPtr("2027-02-12T12:00:00Z"), strPtr("pay_sim_003_1")},
		{"inst_004_1", "ord_004", 1, 23920, "2026-10-01", "paid", strPtr("2026-10-01T08:45:00Z"), strPtr("pay_sim_004_1")},
	}
	for _, inst := range installments {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO payment_installments (
				id, order_id, installment_number, amount_cents, due_date, status, paid_at, payment_reference
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, inst.id, inst.orderID, inst.num, inst.amountCents, inst.dueDate, inst.status, inst.paidAt, inst.paymentReference); err != nil {
			return fmt.Errorf("insert installment %s: %w", inst.id, err)
		}
	}

	// 7. Enrollments (4)
	type seedEnrollment struct {
		id              string
		userID          string
		courseID        string
		editionID       string
		orderID         string
		status          string
		progressPercent int
		enrolledAt      string
		completedAt     *string
		revokedAt       *string
	}
	enrollments := []seedEnrollment{
		{"enr_001", "usr_student_ana", "crs_go_backend", "ed_go_2027_q1", "ord_001", "active", 78, "2027-02-10T10:15:00Z", nil, nil},
		{"enr_002", "usr_student_ana", "crs_testing_ci", "ed_testing_2027_q1", "ord_002", "active", 22, "2027-02-01T09:30:00Z", nil, nil},
		{"enr_003", "usr_student_ana", "crs_flutter_pro", "ed_flutter_2027_q1", "ord_003", "revoked", 0, "2027-02-12T12:00:00Z", nil, strPtr("2027-02-14T16:20:00Z")},
		{"enr_004", "usr_student_sofia", "crs_sql_perf", "ed_sql_2026_q4", "ord_004", "completed", 100, "2026-10-01T08:45:00Z", strPtr("2026-11-28T18:30:00Z"), nil},
	}
	for _, enr := range enrollments {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO enrollments (
				id, user_id, course_id, edition_id, order_id, status,
				progress_percent, enrolled_at, completed_at, revoked_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, enr.id, enr.userID, enr.courseID, enr.editionID, enr.orderID, enr.status,
			enr.progressPercent, enr.enrolledAt, enr.completedAt, enr.revokedAt); err != nil {
			return fmt.Errorf("insert enrollment %s: %w", enr.id, err)
		}
	}

	// 8. Lesson progress (7 for enr_001, 2 for enr_002, 9 for enr_004)
	type seedProgress struct {
		id           string
		enrollmentID string
		lessonID     string
		completedAt  string
	}
	progressRows := []seedProgress{
		{"prg_001_1", "enr_001", "les_go_1_1", "2027-02-11T18:00:00Z"},
		{"prg_001_2", "enr_001", "les_go_1_2", "2027-02-12T18:30:00Z"},
		{"prg_001_3", "enr_001", "les_go_1_3", "2027-02-13T19:00:00Z"},
		{"prg_001_4", "enr_001", "les_go_2_1", "2027-02-15T17:45:00Z"},
		{"prg_001_5", "enr_001", "les_go_2_2", "2027-02-16T18:10:00Z"},
		{"prg_001_6", "enr_001", "les_go_2_3", "2027-02-18T19:20:00Z"},
		{"prg_001_7", "enr_001", "les_go_3_1", "2027-02-20T18:00:00Z"},

		{"prg_002_1", "enr_002", "les_testing_1_1", "2027-02-05T17:00:00Z"},
		{"prg_002_2", "enr_002", "les_testing_1_2", "2027-02-08T17:30:00Z"},

		{"prg_004_1", "enr_004", "les_sql_1_1", "2026-10-05T17:00:00Z"},
		{"prg_004_2", "enr_004", "les_sql_1_2", "2026-10-10T17:00:00Z"},
		{"prg_004_3", "enr_004", "les_sql_1_3", "2026-10-15T17:00:00Z"},
		{"prg_004_4", "enr_004", "les_sql_2_1", "2026-10-22T17:00:00Z"},
		{"prg_004_5", "enr_004", "les_sql_2_2", "2026-10-29T17:00:00Z"},
		{"prg_004_6", "enr_004", "les_sql_2_3", "2026-11-05T17:00:00Z"},
		{"prg_004_7", "enr_004", "les_sql_3_1", "2026-11-14T17:00:00Z"},
		{"prg_004_8", "enr_004", "les_sql_3_2", "2026-11-21T17:00:00Z"},
		{"prg_004_9", "enr_004", "les_sql_3_3", "2026-11-28T18:30:00Z"},
	}
	for _, p := range progressRows {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO lesson_progress (
				id, enrollment_id, lesson_id, completed, completed_at, updated_at
			) VALUES (?, ?, ?, 1, ?, ?)
		`, p.id, p.enrollmentID, p.lessonID, p.completedAt, p.completedAt); err != nil {
			return fmt.Errorf("insert progress %s: %w", p.id, err)
		}
	}

	// 9. Legacy invoices (4) + sequence counters (2026=1, 2027=3)
	type seedInvoice struct {
		id            string
		number        string
		orderID       string
		orderNumber   string
		courseTitle   string
		editionName   string
		customerName  string
		customerEmail string
		totalCents    int64
		issuedAt      string
	}
	invoices := []seedInvoice{
		{"inv_001", "FC-2027-000001", "ord_001", "FC-ORD-2027-0001", "Arquitectura de APIs en Go en Producción", "Edición Primavera 2027", "Ana García López", "ana.test@example.com", 49900, "2027-02-10T10:15:00Z"},
		{"inv_002", "FC-2027-000002", "ord_002", "FC-ORD-2027-0002", "Testing Determinista y Calidad en CI/CD", "Edición Febrero 2027", "Ana García López", "ana.test@example.com", 50316, "2027-02-01T09:30:00Z"},
		{"inv_003", "FC-2027-000003", "ord_003", "FC-ORD-2027-0003", "Flutter Multiplataforma de 0 a Producción", "Edición Marzo 2027", "Ana García López", "ana.test@example.com", 44900, "2027-02-12T12:00:00Z"},
		{"inv_004", "FC-2026-000001", "ord_004", "FC-ORD-2026-0004", "SQL Avanzado y Modelado de Datos Moderno", "Edición Invierno 2026", "Sofía Núñez Álvarez", "sofia.nunez@example.com", 23920, "2026-10-01T08:45:00Z"},
	}
	for _, inv := range invoices {
		base, vat := invoicing.ComputeSpanishVATBreakdown(inv.totalCents)
		issuedTime, _ := time.Parse(time.RFC3339, inv.issuedAt)
		raw := invoicing.BuildRawReceiptText(
			inv.number, inv.orderNumber, inv.courseTitle, inv.editionName,
			inv.customerName, inv.customerEmail, issuedTime, base, vat, inv.totalCents,
		)
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO legacy_invoices (
				id, invoice_number, order_id, customer_name, customer_email,
				subtotal_base_cents, vat_rate_percent, vat_cents, total_cents, issued_at, raw_text
			) VALUES (?, ?, ?, ?, ?, ?, 21, ?, ?, ?, ?)
		`, inv.id, inv.number, inv.orderID, inv.customerName, inv.customerEmail,
			base, vat, inv.totalCents, inv.issuedAt, raw); err != nil {
			return fmt.Errorf("insert legacy invoice %s: %w", inv.id, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO legacy_invoice_seq (year, last_seq) VALUES (2026, 1)`); err != nil {
		return fmt.Errorf("seed legacy_invoice_seq 2026: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO legacy_invoice_seq (year, last_seq) VALUES (2027, 3)`); err != nil {
		return fmt.Errorf("seed legacy_invoice_seq 2027: %w", err)
	}

	// 10. Support tickets (3) + messages (5)
	type seedTicket struct {
		id           string
		ticketNumber string
		userID       string
		courseID     *string
		orderID      *string
		subject      string
		category     string
		status       string
		priority     string
		createdAt    string
		updatedAt    string
	}
	tickets := []seedTicket{
		{
			id: "tkt_001", ticketNumber: "FC-TKT-0001", userID: "usr_student_ana",
			courseID: strPtr("crs_go_backend"), orderID: strPtr("ord_001"),
			subject:  "Duda sobre pool de conexiones SQLite en tests paralelos",
			category: "technical", status: "in_progress", priority: "normal",
			createdAt: "2027-02-18T11:00:00Z", updatedAt: "2027-02-18T14:30:00Z",
		},
		{
			id: "tkt_002", ticketNumber: "FC-TKT-0002", userID: "usr_student_ana",
			courseID: nil, orderID: strPtr("ord_002"),
			subject:  "Consulta sobre el calendario de la tercera cuota con cupón CAMPUS20",
			category: "billing", status: "open", priority: "high",
			createdAt: "2027-03-04T09:15:00Z", updatedAt: "2027-03-04T09:15:00Z",
		},
		{
			id: "tkt_003", ticketNumber: "FC-TKT-0003", userID: "usr_student_sofia",
			courseID: strPtr("crs_sql_perf"), orderID: nil,
			subject:  "Confirmación de tildes en el certificado descargable",
			category: "certificate", status: "resolved", priority: "low",
			createdAt: "2026-11-29T10:00:00Z", updatedAt: "2026-11-29T12:10:00Z",
		},
	}
	for _, t := range tickets {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO support_tickets (
				id, ticket_number, user_id, course_id, order_id, subject,
				category, status, priority, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, t.id, t.ticketNumber, t.userID, t.courseID, t.orderID, t.subject,
			t.category, t.status, t.priority, t.createdAt, t.updatedAt); err != nil {
			return fmt.Errorf("insert ticket %s: %w", t.id, err)
		}
	}

	type seedMessage struct {
		id        string
		ticketID  string
		authorID  string
		body      string
		isStaff   int
		createdAt string
	}
	messages := []seedMessage{
		{"msg_001_1", "tkt_001", "usr_student_ana", "Hola Nino, al lanzar varios subtests paralelos con SQLite en memoria veo que a veces desaparecen las tablas. ¿Debo fijar SetMaxOpenConns(1)?", 0, "2027-02-18T11:00:00Z"},
		{"msg_001_2", "tkt_001", "usr_instructor_nino", "Hola Ana, exactamente: con :memory: cada conexión nueva del pool abre una base de datos distinta. Fija SetMaxOpenConns(1) o crea una base temporal por test con t.TempDir().", 1, "2027-02-18T14:30:00Z"},
		{"msg_002_1", "tkt_002", "usr_student_ana", "Hola, ya he abonado las dos primeras cuotas de 167,72 € del curso de Testing con el cupón CAMPUS20. ¿Puedo adelantar el pago de la tercera cuota desde el panel de pedidos?", 0, "2027-03-04T09:15:00Z"},
		{"msg_003_1", "tkt_003", "usr_student_sofia", "Acabo de terminar todas las lecciones de SQL Avanzado y quería confirmar si mi nombre completo (Sofía Núñez Álvarez) saldrá correctamente acentuado en el certificado.", 0, "2026-11-29T10:00:00Z"},
		{"msg_003_2", "tkt_003", "usr_admin_campus", "¡Enhorabuena Sofía! Sí, el certificado se genera en UTF-8 tanto en HTML como en texto plano respetando todas las tildes y eñes. Ya lo tienes disponible en tu campus.", 1, "2026-11-29T12:10:00Z"},
	}
	for _, m := range messages {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO support_messages (id, ticket_id, author_id, body, is_staff, created_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, m.id, m.ticketID, m.authorID, m.body, m.isStaff, m.createdAt); err != nil {
			return fmt.Errorf("insert ticket message %s: %w", m.id, err)
		}
	}

	// 11. Notifications Outbox (4)
	type seedOutbox struct {
		id              string
		eventType       string
		recipientEmail  string
		recipientUserID string
		subject         string
		body            string
		payloadJSON     string
		status          string
		createdAt       string
		processedAt     *string
	}
	outbox := []seedOutbox{
		{
			id: "ntf_001", eventType: "order.paid", recipientEmail: "ana.test@example.com",
			recipientUserID: "usr_student_ana",
			subject:         "Confirmación de matrícula · Arquitectura de APIs en Go en Producción",
			body:            "Hola Ana García López, hemos confirmado el pago del pedido FC-ORD-2027-0001 por 499,00 €. Tu matrícula ya está activa.",
			payloadJSON:     `{"order_id":"ord_001","order_number":"FC-ORD-2027-0001","paid_cents":49900,"total_cents":49900}`,
			status:          "sent", createdAt: "2027-02-10T10:15:01Z", processedAt: strPtr("2027-02-10T10:15:05Z"),
		},
		{
			id: "ntf_002", eventType: "order.paid", recipientEmail: "ana.test@example.com",
			recipientUserID: "usr_student_ana",
			subject:         "Confirmación de matrícula · Testing Determinista y Calidad en CI/CD",
			body:            "Hola Ana García López, hemos registrado el primer cobro del pedido FC-ORD-2027-0002 (167,72 € de 503,16 €). Tu matrícula ya está activa.",
			payloadJSON:     `{"order_id":"ord_002","order_number":"FC-ORD-2027-0002","paid_cents":16772,"total_cents":50316}`,
			status:          "sent", createdAt: "2027-02-01T09:30:01Z", processedAt: strPtr("2027-02-01T09:30:04Z"),
		},
		{
			id: "ntf_003", eventType: "order.refunded", recipientEmail: "ana.test@example.com",
			recipientUserID: "usr_student_ana",
			subject:         "Reembolso confirmado · Pedido FC-ORD-2027-0003",
			body:            "Hola Ana García López, hemos procesado el reembolso total de 449,00 € correspondiente al pedido FC-ORD-2027-0003. La matrícula asociada ha sido revocada.",
			payloadJSON:     `{"order_id":"ord_003","order_number":"FC-ORD-2027-0003","refunded_cents":44900}`,
			status:          "sent", createdAt: "2027-02-14T16:20:01Z", processedAt: strPtr("2027-02-14T16:20:06Z"),
		},
		{
			id: "ntf_004", eventType: "ticket.replied", recipientEmail: "ana.test@example.com",
			recipientUserID: "usr_student_ana",
			subject:         "Nueva respuesta en tu ticket FC-TKT-0001",
			body:            "Nino Ruano Martín ha respondido a tu ticket 'Duda sobre pool de conexiones SQLite en tests paralelos'.",
			payloadJSON:     `{"ticket_id":"tkt_001","ticket_number":"FC-TKT-0001","message_id":"msg_001_2"}`,
			status:          "pending", createdAt: "2027-02-18T14:30:01Z", processedAt: nil,
		},
	}
	for _, n := range outbox {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO notifications_outbox (
				id, event_type, recipient_email, recipient_user_id,
				subject, body, payload_json, status, created_at, processed_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, n.id, n.eventType, n.recipientEmail, n.recipientUserID,
			n.subject, n.body, n.payloadJSON, n.status, n.createdAt, n.processedAt); err != nil {
			return fmt.Errorf("insert outbox %s: %w", n.id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit seed tx: %w", err)
	}
	return nil
}
