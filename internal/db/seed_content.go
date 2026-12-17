package db

type seedCourse struct {
	ID            string
	Slug          string
	Title         string
	Subtitle      string
	Description   string
	Level         string
	Category      string
	InstructorID  string
	PriceCents    int64
	DurationHours int
	CoverAccent   string
	Published     int
	Key           string
	Modules       []seedModule
}

type seedModule struct {
	ID          string
	Title       string
	Description string
	OrderIndex  int
	Lessons     []seedLesson
}

type seedLesson struct {
	ID              string
	Title           string
	DurationMinutes int
	OrderIndex      int
	IsPreview       int
	ContentMarkdown string
}

type seedEdition struct {
	ID            string
	CourseID      string
	Code          string
	Name          string
	StartDate     string
	EndDate       string
	Capacity      int
	EnrolledCount int
	Status        string
}

func demoEditions() []seedEdition {
	return []seedEdition{
		{
			ID: "ed_go_2027_q1", CourseID: "crs_go_backend", Code: "GO-2027-01",
			Name: "Edición Primavera 2027", StartDate: "2027-02-15", EndDate: "2027-04-15",
			Capacity: 40, EnrolledCount: 1, Status: "active",
		},
		{
			ID: "ed_go_2027_q2", CourseID: "crs_go_backend", Code: "GO-2027-02",
			Name: "Edición Verano 2027", StartDate: "2027-05-10", EndDate: "2027-07-10",
			Capacity: 40, EnrolledCount: 0, Status: "upcoming",
		},
		{
			ID: "ed_react_2027_q1", CourseID: "crs_react_ts", Code: "REACT-2027-01",
			Name: "Edición Marzo 2027", StartDate: "2027-03-01", EndDate: "2027-05-01",
			Capacity: 35, EnrolledCount: 0, Status: "active",
		},
		{
			ID: "ed_flutter_2027_q1", CourseID: "crs_flutter_pro", Code: "FLUTTER-2027-01",
			Name: "Edición Marzo 2027", StartDate: "2027-03-08", EndDate: "2027-05-15",
			Capacity: 30, EnrolledCount: 0, Status: "active",
		},
		{
			ID: "ed_testing_2027_q1", CourseID: "crs_testing_ci", Code: "TEST-2027-01",
			Name: "Edición Febrero 2027", StartDate: "2027-02-22", EndDate: "2027-04-22",
			Capacity: 25, EnrolledCount: 1, Status: "active",
		},
		{
			ID: "ed_sre_2027_q1", CourseID: "crs_k8s_sre", Code: "SRE-2027-01",
			Name: "Edición Abril 2027", StartDate: "2027-04-05", EndDate: "2027-06-05",
			Capacity: 25, EnrolledCount: 0, Status: "upcoming",
		},
		{
			ID: "ed_sql_2026_q4", CourseID: "crs_sql_perf", Code: "SQL-2026-04",
			Name: "Edición Invierno 2026", StartDate: "2026-10-01", EndDate: "2026-11-30",
			Capacity: 50, EnrolledCount: 1, Status: "completed",
		},
		{
			ID: "ed_sql_2027_q1", CourseID: "crs_sql_perf", Code: "SQL-2027-01",
			Name: "Edición Primavera 2027", StartDate: "2027-02-01", EndDate: "2027-04-01",
			Capacity: 50, EnrolledCount: 0, Status: "active",
		},
	}
}

func demoCourses() []seedCourse {
	return []seedCourse{
		{
			ID:            "crs_go_backend",
			Slug:          "arquitectura-apis-go",
			Title:         "Arquitectura de APIs en Go en Producción",
			Subtitle:      "Servicios HTTP mantenibles, SQLite/SQL y dominio puro sin frameworks pesados",
			Description:   "Aprende a diseñar y operar servicios backend en Go 1.27 con net/http estándar, persistencia SQL transaccional, dominio desacoplado de HTTP, pruebas rápidas con -race y observabilidad estructurada lista para producción.",
			Level:         "intermediate",
			Category:      "Backend",
			InstructorID:  "usr_instructor_nino",
			PriceCents:    49900,
			DurationHours: 32,
			CoverAccent:   "#2563EB",
			Published:     1,
			Key:           "go",
			Modules: []seedModule{
				{
					ID:          "mod_go_1",
					Title:       "Fundamentos de arquitectura y límites HTTP",
					Description: "Routing moderno con net/http, middlewares observables y separación estricta entre transporte y dominio.",
					OrderIndex:  1,
					Lessons: []seedLesson{
						{
							ID:              "les_go_1_1",
							Title:           "Diseño de servicios HTTP idiomáticos con net/http",
							DurationMinutes: 25,
							OrderIndex:      1,
							IsPreview:       1,
							ContentMarkdown: "## Objetivos de la lección\n\n- Estructurar rutas explícitas usando `http.NewServeMux()` con patrones `METHOD /ruta/{param}`.\n- Separar handlers de transporte del núcleo de dominio para evitar dependencias circulares.\n- Configurar timeouts explícitos en `http.Server` y cierre ordenado (*graceful shutdown*).\n\n## Conceptos clave\n\nDesde Go 1.22, la biblioteca estándar permite enrutamiento expresivo sin dependencias de terceros. Mantener los handlers delgados reduce el acoplamiento y hace que los tests de dominio corran en milisegundos.\n\n```go\nmux := http.NewServeMux()\nmux.HandleFunc(\"GET /api/v1/courses/{courseId}\", handler.GetCourse)\n\nsrv := &http.Server{\n    Addr:              \":8080\",\n    Handler:           withRequestLogging(mux),\n    ReadHeaderTimeout: 5 * time.Second,\n}\n```\n\n## Ejercicio práctico\n\nExtrae la validación de entrada de un handler JSON a una función pura y comprueba que el dominio no importa `net/http`.",
						},
						{
							ID:              "les_go_1_2",
							Title:           "Middlewares composables, contexto y trazabilidad",
							DurationMinutes: 22,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Propagar `X-Request-Id` y el actor autenticado mediante `context.Context` tipado.\n- Envolver `http.ResponseWriter` para capturar código de estado y latencia real.\n- Garantizar recuperación controlada frente a `panic` devolviendo JSON homogéneo.\n\n## Implementación recomendada\n\n```go\ntype statusRecorder struct {\n    http.ResponseWriter\n    status int\n}\n\nfunc (r *statusRecorder) WriteHeader(code int) {\n    r.status = code\n    r.ResponseWriter.WriteHeader(code)\n}\n```\n\n## Ejercicio práctico\n\nAñade un middleware de registro JSONL y verifica en un test con `httptest.NewRecorder` que cada respuesta incluye la cabecera `X-Request-Id`.",
						},
						{
							ID:              "les_go_1_3",
							Title:           "Contratos JSON estables y sobres de error",
							DurationMinutes: 20,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Traducir errores tipados de dominio (`errors.Is`) a códigos HTTP consistentes.\n- Mantener un único formato de error `{\"error\":{\"code\",\"message\",\"details\"}}`.\n- Evitar filtrar detalles internos de SQL en respuestas `500`.\n\n## Ejemplo de mapeo de errores\n\n```go\nswitch {\ncase errors.Is(err, billing.ErrPaymentDeclined):\n    writeError(w, http.StatusPaymentRequired, \"payment_declined\", \"Pago rechazado\", details)\ncase errors.Is(err, billing.ErrOrderNotRefundable):\n    writeError(w, http.StatusConflict, \"order_not_refundable\", \"El pedido no admite reembolso\", nil)\n}\n```\n\n## Ejercicio práctico\n\nEscribe una tabla de casos (*table-driven test*) que verifique la correspondencia entre todos los errores de negocio y su código HTTP.",
						},
					},
				},
				{
					ID:          "mod_go_2",
					Title:       "Persistencia SQL transaccional y migraciones embebidas",
					Description: "SQLite en modo WAL, integridad referencial, migraciones idempotentes y transacciones atómicas.",
					OrderIndex:  2,
					Lessons: []seedLesson{
						{
							ID:              "les_go_2_1",
							Title:           "SQLite en producción con WAL, claves foráneas y modernc.org/sqlite",
							DurationMinutes: 30,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Activar `PRAGMA journal_mode = WAL`, `foreign_keys = ON` y `busy_timeout` al abrir la conexión.\n- Entender por qué `SetMaxOpenConns(1)` evita errores `SQLITE_BUSY` en cargas concurrentes.\n- Compilar binarios estáticos en Go sin CGO.\n\n## Configuración esencial\n\n```go\nconn.SetMaxOpenConns(1)\n_, err = conn.Exec(\"PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;\")\n```\n\n## Ejercicio práctico\n\nCrea una base de datos en `t.TempDir()`, comprueba que una inserción con clave foránea inexistente falla y valida el rollback.",
						},
						{
							ID:              "les_go_2_2",
							Title:           "Migraciones versionadas con //go:embed",
							DurationMinutes: 24,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Empaquetar ficheros SQL numerados (`001_...`, `002_...`) dentro del binario Go.\n- Registrar cada versión aplicada en `schema_migrations` dentro de una transacción.\n- Garantizar idempotencia al arrancar múltiples veces contra el mismo archivo de base de datos.\n\n## Patrón de ejecución\n\n```go\n//go:embed *.sql\nvar FS embed.FS\n```\n\n## Ejercicio práctico\n\nEjecuta `Migrate` dos veces consecutivas en un test unitario y verifica que la segunda invocación no re-ejecuta ningún script.",
						},
						{
							ID:              "les_go_2_3",
							Title:           "Patrón Outbox transaccional para notificaciones fiables",
							DurationMinutes: 28,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Escribir el cambio de estado de negocio y el evento `notifications_outbox` en la misma transacción SQL.\n- Evitar llamadas síncronas a proveedores externos dentro de transacciones críticas.\n- Diseñar cargas útiles JSON auditables.\n\n## Ejemplo transaccional\n\n```go\ntx, err := db.BeginTx(ctx, nil)\n// 1. Insertar pedido y matrícula\n// 2. Insertar fila 'order.paid' en notifications_outbox usando tx\n// 3. Commit atómico\n```\n\n## Ejercicio práctico\n\nSimula un fallo antes del `Commit` y verifica que no aparece ningún evento huérfano en `notifications_outbox`.",
						},
					},
				},
				{
					ID:          "mod_go_3",
					Title:       "Dominio financiero, seguridad y despliegue fiable",
					Description: "Aritmética en céntimos enteros, autenticación JWT HS256 con rotación de refresh tokens y tests con -race.",
					OrderIndex:  3,
					Lessons: []seedLesson{
						{
							ID:              "les_go_3_1",
							Title:           "Aritmética monetaria exacta en int64 sin coma flotante",
							DurationMinutes: 30,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Representar todos los importes en céntimos enteros (`int64`).\n- Aplicar redondeo *half-up* determinista para recargos y prorrateos.\n- Repartir restos de división entera sin perder ni crear un solo céntimo.\n\n## Distribución exacta en 3 cuotas\n\n```go\nbase := totalCents / 3\nrem := totalCents % 3\ninstallments := []int64{base + rem, base, base}\n```\n\n## Ejercicio práctico\n\nDemuestra mediante un test de propiedades que para cualquier importe entre `0` y `100000` céntimos, la suma de cuotas coincide exactamente con `totalCents`.",
						},
						{
							ID:              "les_go_3_2",
							Title:           "Autenticación JWT HS256, bcrypt y rotación de refresh tokens",
							DurationMinutes: 32,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Firmar y verificar JWT HS256 con `crypto/hmac` y comparación en tiempo constante.\n- Almacenar únicamente el hash SHA-256 de los refresh tokens en SQLite.\n- Rotar y revocar el token antiguo atómicamente en `POST /api/v1/auth/refresh`.\n\n## Verificación en tiempo constante\n\n```go\nif !hmac.Equal(expectedSig, gotSig) {\n    return Claims{}, ErrInvalidToken\n}\n```\n\n## Ejercicio práctico\n\nEscribe un test que compruebe que reutilizar un refresh token ya rotado devuelve `401 Unauthorized`.",
						},
						{
							ID:              "les_go_3_3",
							Title:           "Tests end-to-end con httptest y detección de carreras (-race)",
							DurationMinutes: 26,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Levantar la aplicación completa en memoria con `httptest.NewServer` y SQLite temporal.\n- Verificar el ciclo completo: login, checkout, cuotas, factura y reembolso.\n- Mantener la suite completa por debajo de 15 segundos con `go test -race ./...`.\n\n## Ejecución recomendada en CI\n\n```bash\ngo vet ./...\ngo test -race -count=1 ./...\n```\n\n## Ejercicio práctico\n\nAñade una prueba concurrente de dos peticiones simultáneas sobre la misma edición con capacidad 1 y verifica que solo una obtiene `201 Created`.",
						},
					},
				},
			},
		},
		{
			ID:            "crs_react_ts",
			Slug:          "react-typescript-escala",
			Title:         "React 19 y TypeScript a Escala",
			Subtitle:      "Contratos OpenAPI tipados, estado predecible y pruebas con Vitest",
			Description:   "Domina React 19 con TypeScript estricto generando tipos directamente desde OpenAPI 3.0, gestionando sesiones con renovación automática de tokens y construyendo interfaces SaaS accesibles y rápidas.",
			Level:         "intermediate",
			Category:      "Frontend",
			InstructorID:  "usr_instructor_carlos",
			PriceCents:    44900,
			DurationHours: 28,
			CoverAccent:   "#0D9488",
			Published:     1,
			Key:           "react",
			Modules: []seedModule{
				{
					ID:          "mod_react_1",
					Title:       "Contratos tipados y cliente HTTP resiliente",
					Description: "Generación automática de tipos con openapi-typescript y manejo uniforme de errores API.",
					OrderIndex:  1,
					Lessons: []seedLesson{
						{
							ID:              "les_react_1_1",
							Title:           "Generación de tipos desde OpenAPI 3.0 con openapi-typescript",
							DurationMinutes: 24,
							OrderIndex:      1,
							IsPreview:       1,
							ContentMarkdown: "## Objetivos de la lección\n\n- Eliminar tipos manuales duplicados generando `src/api/schema.d.ts` desde `openapi.yaml`.\n- Detectar cambios incompatibles en CI mediante `tsc --noEmit`.\n- Garantizar que los importes monetarios permanecen como `number` entero en céntimos.\n\n## Flujo de generación\n\n```bash\nnpx openapi-typescript openapi/openapi.yaml -o src/api/schema.d.ts\nnpm run openapi:typecheck\n```\n\n## Ejercicio práctico\n\nRevisa el tipo `components['schemas']['OrderDetail']` y crea un wrapper tipado para `GET /api/v1/orders/{orderId}`.",
						},
						{
							ID:              "les_react_1_2",
							Title:           "Cliente fetch con Bearer automático y refresco transparente en 401",
							DurationMinutes: 28,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Interceptar respuestas `401` y reintentar la petición una sola vez tras refrescar el token.\n- Evitar tormentas de refresh cuando varias peticiones caducan a la vez.\n- Parsear el sobre estándar `ErrorResponse` para mostrar mensajes claros en español.\n\n## Patrón de promesa compartida\n\n```ts\nlet refreshInFlight: Promise<string | null> | null = null;\nexport function ensureFreshToken(): Promise<string | null> {\n  if (!refreshInFlight) {\n    refreshInFlight = rotateRefreshToken().finally(() => { refreshInFlight = null; });\n  }\n  return refreshInFlight;\n}\n```\n\n## Ejercicio práctico\n\nEscribe un test en Vitest simulando un `401` seguido de un refresh exitoso y verifica que la petición original se reintenta exactamente una vez.",
						},
						{
							ID:              "les_react_1_3",
							Title:           "Formateo monetario en es-ES y cifras tabulares",
							DurationMinutes: 18,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Convertir céntimos enteros (`49900`) a formato español (`499,00 €`) sin errores de redondeo.\n- Aplicar `tabular-nums` en tablas financieras para alinear decimales verticalmente.\n- Diseñar un componente `<Money cents={order.total_cents} />` reutilizable.\n\n## Implementación limpia\n\n```ts\nexport function formatCents(cents: number): string {\n  const euros = cents / 100;\n  return new Intl.NumberFormat('es-ES', { style: 'currency', currency: 'EUR' }).format(euros);\n}\n```\n\n## Ejercicio práctico\n\nCubre con tests unitarios los valores `0`, `99`, `49900`, `50316` y `-5000`.",
						},
					},
				},
				{
					ID:          "mod_react_2",
					Title:       "Arquitectura de pantallas y flujos complejos",
					Description: "Rutas protegidas por rol, formularios de checkout con cupones y lector de lecciones Markdown.",
					OrderIndex:  2,
					Lessons: []seedLesson{
						{
							ID:              "les_react_2_1",
							Title:           "Protección de rutas basada en roles (student, instructor, admin)",
							DurationMinutes: 22,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Crear un `AuthContext` hidratado al arrancar desde `GET /api/v1/auth/me`.\n- Restringir rutas administrativas con `<ProtectedRoute roles={['admin']} />`.\n- Preservar la ruta solicitada para redirigir tras el inicio de sesión.\n\n## Componente de guarda\n\n```tsx\nif (!user) return <Navigate to=\"/login\" replace />;\nif (roles && !roles.includes(user.role)) return <Navigate to=\"/\" replace />;\n```\n\n## Ejercicio práctico\n\nVerifica que una alumna autenticada no puede renderizar `/admin` y ve un aviso o redirección controlada.",
						},
						{
							ID:              "les_react_2_2",
							Title:           "Diseño de un checkout interactivo con validación en vivo de cupones",
							DurationMinutes: 30,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Consultar `POST /api/v1/coupons/validate` al cambiar el plan de pago o el código de cupón.\n- Mostrar claramente el recargo del +5 % en 3 cuotas y el calendario de cobros.\n- Deshabilitar el envío mientras la pasarela procesa el cargo para evitar dobles clics.\n\n## Estado derivado\n\nDelegar el cálculo final al backend garantiza que Web, Mobile y API muestren siempre los mismos céntimos exactos.\n\n## Ejercicio práctico\n\nAñade feedback visual diferenciado cuando un cupón está caducado frente a cuando está agotado.",
						},
						{
							ID:              "les_react_2_3",
							Title:           "Renderizado seguro de Markdown y seguimiento de progreso",
							DurationMinutes: 25,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Renderizar títulos, listas y bloques de código sin inyectar HTML crudo (`dangerouslySetInnerHTML`).\n- Sincronizar el checkbox de lección completada con `PUT /api/v1/enrollments/{id}/lessons/{lessonId}/progress`.\n- Actualizar la barra de progreso y desbloquear la descarga del certificado al llegar al 100 %.\n\n## Ejercicio práctico\n\nImplementa un parser ligero de bloques Markdown que escape entidades HTML antes de construir nodos React.",
						},
					},
				},
				{
					ID:          "mod_react_3",
					Title:       "Testing de componentes y calidad en CI",
					Description: "Pruebas rápidas con Vitest + Testing Library, accesibilidad básica y builds deterministas.",
					OrderIndex:  3,
					Lessons: []seedLesson{
						{
							ID:              "les_react_3_1",
							Title:           "Pruebas de comportamiento con Vitest y Testing Library",
							DurationMinutes: 26,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Escribir tests centrados en roles ARIA y texto visible, no en clases CSS.\n- Mockear respuestas HTTP de forma determinista por test.\n- Ejecutar `vitest run` sin modo watch en CI.\n\n## Ejemplo de aserción\n\n```ts\nexpect(await screen.findByText('499,00 €')).toBeInTheDocument();\n```\n\n## Ejercicio práctico\n\nEscribe un test de `LoginPage` que verifique que los 3 botones de acceso rápido demo invocan el login con la cuenta esperada.",
						},
						{
							ID:              "les_react_3_2",
							Title:           "Sistemas de diseño ligeros con tokens CSS y Tailwind",
							DurationMinutes: 20,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Centralizar colores semánticos (`--color-primary`, `--color-surface`) y badges de estado.\n- Mantener contraste AA en textos secundarios y etiquetas.\n- Reutilizar la misma paleta en Web y Mobile.\n\n## Ejercicio práctico\n\nCrea un componente `StatusBadge` con mapeo exhaustivo en TypeScript para todos los estados de pedidos, matrículas y tickets.",
						},
						{
							ID:              "les_react_3_3",
							Title:           "Pipelines rápidos de frontend: typecheck, lint, test y build",
							DurationMinutes: 19,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Ordenar los pasos de CI de más rápido a más costoso (`openapi:typecheck` → `lint` → `test` → `build`).\n- Usar `npm ci` para instalaciones reproducibles desde `package-lock.json`.\n- Revisar el tamaño del bundle generado por Vite.\n\n## Ejercicio práctico\n\nComprueba que un cambio de tipo en `schema.d.ts` rompe inmediatamente `npm run openapi:typecheck`.",
						},
					},
				},
			},
		},
		{
			ID:            "crs_flutter_pro",
			Slug:          "flutter-multiplataforma-pro",
			Title:         "Flutter Multiplataforma de 0 a Producción",
			Subtitle:      "Una sola base de código Material 3 para Web, Android e iOS",
			Description:   "Construye aplicaciones cliente robustas con Flutter 3 y Dart 3: navegación adaptativa con NavigationBar y NavigationRail, clientes REST tipados, persistencia de sesión y pruebas de widgets ejecutables sin emulador en CI.",
			Level:         "intermediate",
			Category:      "Mobile",
			InstructorID:  "usr_instructor_carlos",
			PriceCents:    49900,
			DurationHours: 36,
			CoverAccent:   "#4F46E5",
			Published:     1,
			Key:           "flutter",
			Modules: []seedModule{
				{
					ID:          "mod_flutter_1",
					Title:       "Material 3, temas compartidos y diseño adaptativo",
					Description: "Configuración de ColorScheme, tipografía tabular y shells responsivos móvil/escritorio.",
					OrderIndex:  1,
					Lessons: []seedLesson{
						{
							ID:              "les_flutter_1_1",
							Title:           "Diseño de un sistema de temas Material 3 coherente con Web",
							DurationMinutes: 25,
							OrderIndex:      1,
							IsPreview:       1,
							ContentMarkdown: "## Objetivos de la lección\n\n- Configurar `ThemeData(useMaterial3: true)` con tokens exactos de color y radios.\n- Aplicar `FontFeature.tabularFigures()` en cifras de precios y cuotas.\n- Construir tarjetas planas con borde sutil sin exceso de sombras.\n\n## Fragmento clave\n\n```dart\nfinal colorScheme = ColorScheme.fromSeed(\n  seedColor: const Color(0xFF2563EB),\n  primary: const Color(0xFF2563EB),\n  secondary: const Color(0xFF0D9488),\n  surface: const Color(0xFFFFFFFF),\n);\n```\n\n## Ejercicio práctico\n\nCrea una extensión de tema para las tríadas semánticas de estado (`success`, `warning`, `info`, `danger`, `neutral`).",
						},
						{
							ID:              "les_flutter_1_2",
							Title:           "Navegación adaptativa: NavigationBar en móvil y NavigationRail en Web",
							DurationMinutes: 24,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Cambiar dinámicamente entre `NavigationBar` (`< 720px`) y `NavigationRail` (`>= 720px`) con `LayoutBuilder`.\n- Preservar el estado de cada pestaña al cambiar el tamaño de la ventana.\n- Mantener accesibilidad con etiquetas claras en español.\n\n## Ejemplo con LayoutBuilder\n\n```dart\nLayoutBuilder(\n  builder: (context, constraints) {\n    final wide = constraints.maxWidth >= 720;\n    return wide ? _buildRailScaffold() : _buildBarScaffold();\n  },\n);\n```\n\n## Ejercicio práctico\n\nComprueba en un widget test cómo cambia el shell al ajustar `tester.view.physicalSize`.",
						},
						{
							ID:              "les_flutter_1_3",
							Title:           "Configuración multi-entorno con --dart-define",
							DurationMinutes: 18,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Inyectar `API_BASE_URL` en tiempo de compilación con `String.fromEnvironment`.\n- Resolver las diferencias entre `localhost` (Web/iOS) y `10.0.2.2` (emulador Android).\n- Evitar URLs hardcodeadas dispersas por las pantallas.\n\n## Configuración centralizada\n\n```dart\nconst apiBaseUrl = String.fromEnvironment(\n  'API_BASE_URL',\n  defaultValue: 'http://localhost:8080',\n);\n```\n\n## Ejercicio práctico\n\nArranca la app en Chrome en el puerto `8081` apuntando al backend local en `:8080`.",
						},
					},
				},
				{
					ID:          "mod_flutter_2",
					Title:       "Modelos inmutables, consumo REST y autenticación",
					Description: "Deserialización segura de enteros en céntimos, cliente HTTP y renovación de sesión.",
					OrderIndex:  2,
					Lessons: []seedLesson{
						{
							ID:              "les_flutter_2_1",
							Title:           "Modelos Dart inmutables y salvaguarda de importes en int",
							DurationMinutes: 28,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Modelar `Order`, `Course`, `Enrollment` y `Ticket` como clases inmutables con `fromJson`.\n- Asegurar que todos los campos `*_cents` se leen estrictamente como `int`, nunca `double`.\n- Formatear importes en `es-ES` sin dependencias pesadas.\n\n## Lectura estricta de enteros\n\n```dart\nfinal totalCents = (json['total_cents'] as num).toInt();\n```\n\n## Ejercicio práctico\n\nEscribe un test unitario que verifique que `OrderSummary.fromJson` preserva `totalCents == 50316` como `int`.",
						},
						{
							ID:              "les_flutter_2_2",
							Title:           "AuthStore con ChangeNotifier y SharedPreferences",
							DurationMinutes: 26,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Persistir tokens de sesión de forma limpia y restaurarlos al abrir la app.\n- Implementar cierre de sesión que revoca el refresh token en el backend.\n- Exponer accesos demo de un clic para acelerar pruebas locales.\n\n## Ejercicio práctico\n\nAñade un manejo explícito de sesión expirada que limpie las credenciales y devuelva al usuario a `LoginScreen`.",
						},
						{
							ID:              "les_flutter_2_3",
							Title:           "Gestión de estados de carga, vacío y error de API",
							DurationMinutes: 22,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Traducir `ErrorResponse` del backend a mensajes útiles en `SnackBar` o banners inline.\n- Implementar `RefreshIndicator` en listados de catálogo, pedidos y soporte.\n- Evitar fugas de estado verificando `mounted` tras llamadas `async`.\n\n## Ejercicio práctico\n\nSimula un error `402 payment_declined` en el checkout y comprueba que el usuario puede cambiar a `tok_ok` sin perder los datos del formulario.",
						},
					},
				},
				{
					ID:          "mod_flutter_3",
					Title:       "Testing automatizado en Linux sin emulador",
					Description: "Pruebas unitarias, widget tests con cliente HTTP inyectable y análisis estático.",
					OrderIndex:  3,
					Lessons: []seedLesson{
						{
							ID:              "les_flutter_3_1",
							Title:           "Inyección de http.Client para tests 100 % deterministas",
							DurationMinutes: 27,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Aceptar un `http.Client` opcional en `ApiClient` para inyectar `MockClient` en pruebas.\n- Validar cabeceras `Authorization: Bearer ...` y cuerpos JSON enviados.\n- Ejecutar toda la suite en `ubuntu-latest` sin levantar emulador Android ni simulador iOS.\n\n## Ejercicio práctico\n\nCrea un `MockClient` que devuelva el catálogo de 6 cursos y comprueba el filtrado por categoría.",
						},
						{
							ID:              "les_flutter_3_2",
							Title:           "Widget tests de flujos críticos (Login, Catálogo y Pedidos)",
							DurationMinutes: 30,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Probar interacciones reales con `tester.tap`, `tester.enterText` y `tester.pumpAndSettle`.\n- Verificar renderizado de precios en formato español y badges de estado.\n- Aislar pruebas usando `SharedPreferences.setMockInitialValues({})`.\n\n## Ejercicio práctico\n\nEscribe un widget test que verifique los 3 chips de cuenta demo en `LoginScreen`.",
						},
						{
							ID:              "les_flutter_3_3",
							Title:           "Análisis estático estricto y pipeline CI con flutter-action",
							DurationMinutes: 20,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Configurar `analysis_options.yaml` con reglas `flutter_lints`.\n- Garantizar cero avisos en `flutter analyze` antes de fusionar PRs.\n- Cachear el SDK de Flutter en GitHub Actions para mantener el CI por debajo de 2 minutos.\n\n## Ejercicio práctico\n\nEjecuta `flutter analyze && flutter test` localmente y corrige cualquier advertencia de tipos o `const`.",
						},
					},
				},
			},
		},
		{
			ID:            "crs_testing_ci",
			Slug:          "testing-calidad-determinista",
			Title:         "Testing Determinista y Calidad en CI/CD",
			Subtitle:      "Pruebas rápidas, invariantes de arquitectura, mutación y pipelines confiables",
			Description:   "Diseña redes de seguridad deterministas que detectan regresiones antes de llegar a producción: pruebas unitarias de dominio, tests de contrato OpenAPI, pruebas basadas en propiedades y pipelines de CI reproducibles.",
			Level:         "advanced",
			Category:      "Calidad",
			InstructorID:  "usr_instructor_nino",
			PriceCents:    59900,
			DurationHours: 40,
			CoverAccent:   "#D97706",
			Published:     1,
			Key:           "testing",
			Modules: []seedModule{
				{
					ID:          "mod_testing_1",
					Title:       "Estrategia de testing determinista",
					Description: "Pirámide práctica, eliminación de tests frágiles y doubles deterministas.",
					OrderIndex:  1,
					Lessons: []seedLesson{
						{
							ID:              "les_testing_1_1",
							Title:           "Por qué el determinismo es la base de la velocidad en ingeniería",
							DurationMinutes: 25,
							OrderIndex:      1,
							IsPreview:       1,
							ContentMarkdown: "## Objetivos de la lección\n\n- Identificar las principales fuentes de *flakiness*: relojes reales, red externa, estado compartido y aleatoriedad.\n- Sustituir dependencias externas de pago por pasarelas deterministas (`tok_ok` / `tok_decline`).\n- Medir el tiempo de feedback local y en CI.\n\n## Regla práctica\n\nUn test intermitente enseña al equipo a ignorar el rojo en CI. Aísla relojes, bases de datos temporales (`t.TempDir()`) y puertos efímeros.\n\n## Ejercicio práctico\n\nAudita una suite de pruebas existente y elimina cualquier llamada a `time.Sleep` sustituyéndola por sincronización explícita.",
						},
						{
							ID:              "les_testing_1_2",
							Title:           "Table-driven tests y cobertura de bordes financieros",
							DurationMinutes: 30,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Escribir pruebas orientadas a casos límite: importe cero, 1 céntimo, resto módulo 3, cupones que exceden el subtotal.\n- Verificar invariantes globales en lugar de memorizar únicamente un ejemplo.\n- Mantener mensajes de fallo descriptivos que aceleren el diagnóstico.\n\n## Ejemplo de invariante\n\n```go\nvar sum int64\nfor _, inst := range schedule {\n    sum += inst\n}\nif sum != total {\n    t.Fatalf(\"suma de cuotas %d != total %d\", sum, total)\n}\n```\n\n## Ejercicio práctico\n\nAñade casos límite para cupones fijos mayores que el precio del curso y verifica que el total nunca es negativo.",
						},
						{
							ID:              "les_testing_1_3",
							Title:           "Aislamiento de bases de datos con SQLite en memoria y TempDir",
							DurationMinutes: 24,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Crear una instancia de SQLite limpia por test con migraciones reales aplicadas.\n- Evitar mocks falsos de SQL que ocultan errores de restricciones `CHECK` o `FOREIGN KEY`.\n- Reducir el coste de bcrypt en pruebas mediante `bcrypt.MinCost`.\n\n## Ejercicio práctico\n\nConstruye un helper `newTestDB(t)` que aplique las 13 migraciones y registre `t.Cleanup` para cerrar la conexión.",
						},
					},
				},
				{
					ID:          "mod_testing_2",
					Title:       "Contratos, caracterización de código legacy y arquitectura",
					Description: "Pruebas de contrato HTTP, caracterización antes de refactorizar y fitness functions.",
					OrderIndex:  2,
					Lessons: []seedLesson{
						{
							ID:              "les_testing_2_1",
							Title:           "Tests de caracterización para domar módulos legacy sin romper nada",
							DurationMinutes: 32,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Documentar el comportamiento observable real de un módulo heredado antes de tocar una sola línea.\n- Fijar formatos de salida, redondeos de impuestos y secuencias numéricas.\n- Distinguir bugs reales de comportamientos esperados por clientes existentes.\n\n## Ejercicio práctico\n\nEscribe una batería de pruebas de caracterización sobre el cálculo de IVA 21 % incluido y la numeración `FC-YYYY-NNNNNN`.",
						},
						{
							ID:              "les_testing_2_2",
							Title:           "Fitness functions de arquitectura en Go con go/parser",
							DurationMinutes: 30,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Automatizar reglas de arquitectura como pruebas unitarias ejecutadas en cada PR.\n- Comprobar mediante AST que `internal/billing` nunca importa `net/http`.\n- Detectar tipos `float32`/`float64` en structs de dominio financiero.\n\n## Ejercicio práctico\n\nInspecciona el paquete `go/parser` y lista todos los imports de los archivos `.go` dentro de un directorio.",
						},
						{
							ID:              "les_testing_2_3",
							Title:           "Evolución segura de APIs con OpenAPI y Expand & Contract",
							DurationMinutes: 28,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Detectar cambios disruptivos (*breaking changes*) comparando especificaciones OpenAPI.\n- Aplicar el patrón Expand & Contract para renombrar campos sin romper clientes móviles antiguos.\n- Coordinar cambios entre backend, web y móvil.\n\n## Ejercicio práctico\n\nDiseña un plan en tres pasos para migrar un campo JSON sin tiempo de inactividad.",
						},
					},
				},
				{
					ID:          "mod_testing_3",
					Title:       "Mutation testing y CI endurecido",
					Description: "Medir la fuerza real de los tests con mutantes y proteger los flujos de integración continua.",
					OrderIndex:  3,
					Lessons: []seedLesson{
						{
							ID:              "les_testing_3_1",
							Title:           "Más allá de la cobertura de líneas: introducción al mutation testing",
							DurationMinutes: 35,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Comprender por qué un 95 % de cobertura puede ocultar aserciones débiles.\n- Analizar mutantes supervivientes en condicionales de frontera (`>=` vs `>`).\n- Priorizar mutation testing en módulos de alto riesgo como facturación y autenticación.\n\n## Ejercicio práctico\n\nCambia mentalmente `current_uses >= max_uses` por `current_uses > max_uses` y comprueba si tu suite detecta la mutación.",
						},
						{
							ID:              "les_testing_3_2",
							Title:           "Seguridad en CI/CD: permisos mínimos y cadena de suministro",
							DurationMinutes: 26,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Entender el riesgo de referenciar GitHub Actions con etiquetas mutables como `@v4`.\n- Aplicar `permissions: {}` por defecto y otorgar solo los permisos indispensables por job.\n- Detectar secretos accidentales y patrones inseguros antes del merge.\n\n## Ejercicio práctico\n\nRevisa un workflow `.github/workflows/ci.yml` y enumera qué permisos implícitos recibe el `GITHUB_TOKEN`.",
						},
						{
							ID:              "les_testing_3_3",
							Title:           "Evidencias verificables en Pull Requests y revisión efectiva",
							DurationMinutes: 24,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Adjuntar trazas verificables de tests, análisis estático y cambios de esquema a cada PR.\n- Separar claramente quién genera un cambio de quién lo aprueba.\n- Reducir el tiempo de revisión humana con diffs enfocados y verificables.\n\n## Ejercicio práctico\n\nRedacta una plantilla de checklist técnico para cambios que tocan migraciones SQL o lógica de pagos.",
						},
					},
				},
			},
		},
		{
			ID:            "crs_k8s_sre",
			Slug:          "observabilidad-sre-practico",
			Title:         "Observabilidad y SRE Práctico con OpenTelemetry",
			Subtitle:      "Logs estructurados, trazas, SLOs y respuesta ordenada a incidentes",
			Description:   "Aprende a operar servicios en producción con criterio SRE: telemetría estructurada con esquemas versionados, presupuestos de error, runbooks accionables y postmortems sin culpables orientados a prevención.",
			Level:         "advanced",
			Category:      "DevOps",
			InstructorID:  "usr_instructor_nino",
			PriceCents:    64900,
			DurationHours: 42,
			CoverAccent:   "#DC2626",
			Published:     1,
			Key:           "sre",
			Modules: []seedModule{
				{
					ID:          "mod_sre_1",
					Title:       "Telemetría estructurada y señales clave",
					Description: "Logs JSONL versionados, correlación por requestId/runId y las cuatro señales doradas.",
					OrderIndex:  1,
					Lessons: []seedLesson{
						{
							ID:              "les_sre_1_1",
							Title:           "Diseño de logs JSONL con schemaVersion y correlación extremo a extremo",
							DurationMinutes: 28,
							OrderIndex:      1,
							IsPreview:       1,
							ContentMarkdown: "## Objetivos de la lección\n\n- Definir un contrato de log JSONL estable (`schemaVersion`, `requestId`, `runId`, `route`, `status`, `latencyMs`).\n- Evitar texto libre difícil de consultar con `jq` o agregadores.\n- Correlacionar respuestas HTTP del cliente con líneas exactas del servidor usando `X-Request-Id`.\n\n## Ejemplo de consulta rápida con jq\n\n```bash\njq 'select(.status >= 500) | {timestamp, requestId, route, error}' server.jsonl\n```\n\n## Ejercicio práctico\n\nFiltra las peticiones lentas (`latencyMs > 100`) agrupadas por ruta sobre un archivo JSONL de ejemplo.",
						},
						{
							ID:              "les_sre_1_2",
							Title:           "Métricas RED y USE: latencia, tráfico, errores y saturación",
							DurationMinutes: 30,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Diferenciar percentiles (`p50`, `p95`, `p99`) de la media aritmética.\n- Definir indicadores de nivel de servicio (SLI) directamente ligados a la experiencia del alumno.\n- Evitar explosión de cardinalidad normalizando rutas (`/api/v1/orders/{orderId}`).\n\n## Ejercicio práctico\n\nCalcula el porcentaje de errores `5xx` sobre una ventana de 1.000 peticiones y compáralo con un SLO del `99,9 %`.",
						},
						{
							ID:              "les_sre_1_3",
							Title:           "Privacidad en telemetría: prevención de fugas de PII en logs",
							DurationMinutes: 26,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Identificar campos sensibles que nunca deben aparecer en claro en logs (tokens, contraseñas, correos en trazas externas).\n- Diseñar sanitizadores deterministas antes de exportar telemetría a sistemas compartidos.\n- Validar reglas de redacción en tests automatizados.\n\n## Ejercicio práctico\n\nEnumera qué campos de `factory-api` podrían exponer PII si se vuelca el cuerpo HTTP completo en un error.",
						},
					},
				},
				{
					ID:          "mod_sre_2",
					Title:       "Trazas distribuidas y OpenTelemetry",
					Description: "Instrumentación con spans, propagación W3C Trace Context y diagnóstico de cuellos de botella.",
					OrderIndex:  2,
					Lessons: []seedLesson{
						{
							ID:              "les_sre_2_1",
							Title:           "Modelo de datos de OpenTelemetry: trazas, spans y atributos",
							DurationMinutes: 32,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Comprender la relación padre-hijo entre spans HTTP, dominio y SQL.\n- Añadir atributos semánticos sin saturar el backend de trazas.\n- Exportar trazas vía OTLP hacia un colector local.\n\n## Ejercicio práctico\n\nDibuja el árbol de spans para `POST /api/v1/orders/checkout` incluyendo validación de cupón, pasarela, matrícula, factura y outbox.",
						},
						{
							ID:              "les_sre_2_2",
							Title:           "Diagnóstico de bloqueos y latencia de cola en servicios Go",
							DurationMinutes: 30,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Detectar contención de locks y transacciones SQL demasiado largas.\n- Usar `pprof` y métricas de runtime para inspeccionar goroutines.\n- Configurar timeouts realistas entre cliente y servidor.\n\n## Ejercicio práctico\n\nIdentifica por qué mantener una llamada de red externa dentro de una transacción `BEGIN ... COMMIT` degrada todo el servicio.",
						},
						{
							ID:              "les_sre_2_3",
							Title:           "SLOs, presupuestos de error y alertas accionables",
							DurationMinutes: 25,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Redactar alertas por tasa de consumo de error (*burn rate*) en lugar de umbrales ruidosos.\n- Vincular cada alerta a un runbook ejecutable.\n- Reducir la fatiga de guardia priorizando síntomas sobre causas internas.\n\n## Ejercicio práctico\n\nDefine un SLO de disponibilidad y latencia para el endpoint de checkout.",
						},
					},
				},
				{
					ID:          "mod_sre_3",
					Title:       "Respuesta a incidentes, runbooks y postmortems",
					Description: "Triaje en solo lectura, mitigación segura, informes IR-YYYYMMDD-NNN y aprendizaje continuo.",
					OrderIndex:  3,
					Lessons: []seedLesson{
						{
							ID:              "les_sre_3_1",
							Title:           "Runbooks de triaje en solo lectura e identificación de causa raíz",
							DurationMinutes: 28,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Seguir un protocolo de triaje que nunca modifica datos de producción durante la investigación inicial.\n- Cruzar logs JSONL con consultas SQL de integridad (`refunded_cents > paid_cents`, cuotas incoherentes).\n- Clasificar severidades `P1`, `P2` y `P3`.\n\n## Consulta de integridad\n\n```sql\nSELECT id, paid_cents, refunded_cents\nFROM orders\nWHERE refunded_cents > paid_cents;\n```\n\n## Ejercicio práctico\n\nPrepara tres consultas SQL de solo lectura para auditar la consistencia entre `orders`, `payment_installments` y `enrollments`.",
						},
						{
							ID:              "les_sre_3_2",
							Title:           "De incidente a regresión cubierta: flujo rojo-verde controlado",
							DurationMinutes: 26,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Reproducir el incidente primero en un test automatizado que falle.\n- Aplicar el fix mínimo mediante PR revisado por una persona antes de desplegar.\n- Nunca parchear producción a mano sin dejar trazabilidad en Git.\n\n## Ejercicio práctico\n\nDocumenta el flujo completo desde la apertura de `IR-20270315-001` hasta la verificación tras el despliegue.",
						},
						{
							ID:              "les_sre_3_3",
							Title:           "Postmortems sin culpables y acciones preventivas medibles",
							DurationMinutes: 22,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Redactar líneas temporales objetivas con marcas UTC y evidencias de logs.\n- Convertir causas contribuyentes en acciones preventivas con responsable y criterio de cierre.\n- Evitar recomendaciones genéricas como 'tener más cuidado'.\n\n## Ejercicio práctico\n\nCompleta la plantilla de `docs/runbooks/incident-response.md` para un escenario simulado de fallo en el pago de cuotas.",
						},
					},
				},
			},
		},
		{
			ID:            "crs_sql_perf",
			Slug:          "sql-modelado-datos-moderno",
			Title:         "SQL Avanzado y Modelado de Datos Moderno",
			Subtitle:      "Integridad relacional, índices compuestos, CTEs y consultas de alto rendimiento",
			Description:   "Domina el diseño relacional pragmático desde los fundamentos hasta consultas analíticas avanzadas: restricciones CHECK y UNIQUE, índices selectivos, planes de ejecución EXPLAIN QUERY PLAN y modelado financiero auditable.",
			Level:         "beginner",
			Category:      "Datos",
			InstructorID:  "usr_instructor_carlos",
			PriceCents:    29900,
			DurationHours: 20,
			CoverAccent:   "#059669",
			Published:     1,
			Key:           "sql",
			Modules: []seedModule{
				{
					ID:          "mod_sql_1",
					Title:       "Modelado relacional e invariantes en el esquema",
					Description: "Claves primarias, claves foráneas, restricciones CHECK y unicidad compuesta.",
					OrderIndex:  1,
					Lessons: []seedLesson{
						{
							ID:              "les_sql_1_1",
							Title:           "Proteger reglas de negocio directamente en SQL con CHECK y UNIQUE",
							DurationMinutes: 20,
							OrderIndex:      1,
							IsPreview:       1,
							ContentMarkdown: "## Objetivos de la lección\n\n- Traducir invariantes críticas a restricciones `CHECK`, `NOT NULL` y `UNIQUE`.\n- Evitar datos corruptos incluso si otro servicio o script escribe en la tabla.\n- Modelar estados enumerados explícitos en SQLite y PostgreSQL.\n\n## Ejemplo real de esquema\n\n```sql\nCREATE TABLE payment_installments (\n    id TEXT PRIMARY KEY,\n    order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,\n    installment_number INTEGER NOT NULL CHECK(installment_number BETWEEN 1 AND 3),\n    amount_cents INTEGER NOT NULL CHECK(amount_cents >= 0),\n    UNIQUE(order_id, installment_number)\n);\n```\n\n## Ejercicio práctico\n\nIntenta insertar una cuota con `installment_number = 4` y observa cómo el motor rechaza la operación.",
						},
						{
							ID:              "les_sql_1_2",
							Title:           "Relaciones 1:N, N:M y borrado controlado con ON DELETE",
							DurationMinutes: 22,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Elegir conscientemente entre `ON DELETE CASCADE` y restricción por defecto.\n- Proteger entidades financieras (`orders`, `legacy_invoices`) frente a borrados accidentales.\n- Diseñar tablas de progreso (`lesson_progress`) con `UNIQUE(enrollment_id, lesson_id)`.\n\n## Ejercicio práctico\n\nExplica por qué `enrollments.order_id` lleva `UNIQUE` y no debe borrarse en cascada desde `courses`.",
						},
						{
							ID:              "les_sql_1_3",
							Title:           "Fechas ISO-8601 UTC e importes enteros en SQL",
							DurationMinutes: 18,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Almacenar timestamps en formato RFC 3339 UTC (`2027-02-22T18:00:00Z`) para ordenación léxica exacta.\n- Guardar importes monetarios como `INTEGER` en céntimos en lugar de `REAL`.\n- Evitar ambigüedades de zona horaria en caducidades de cupones.\n\n## Ejercicio práctico\n\nCompara una ordenación por fecha `DD/MM/YYYY` frente a `YYYY-MM-DD` en una consulta `ORDER BY`.",
						},
					},
				},
				{
					ID:          "mod_sql_2",
					Title:       "Consultas expresivas: JOINs, agregaciones y CTEs",
					Description: "Agregaciones exactas, LEFT JOIN sin duplicados y consultas legibles con WITH.",
					OrderIndex:  2,
					Lessons: []seedLesson{
						{
							ID:              "les_sql_2_1",
							Title:           "Agregaciones precisas con GROUP BY y COALESCE",
							DurationMinutes: 24,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Calcular métricas de catálogo y progreso sin caer en el problema N+1.\n- Manejar grupos vacíos con `COALESCE(COUNT(...), 0)`.\n- Evitar multiplicaciones involuntarias al unir varias tablas 1:N en la misma consulta.\n\n## Consulta de ejemplo\n\n```sql\nSELECT c.id, c.title, COUNT(l.id) AS lessons_count\nFROM courses c\nLEFT JOIN lessons l ON l.course_id = c.id\nGROUP BY c.id;\n```\n\n## Ejercicio práctico\n\nObtén para cada edición el número de plazas libres (`capacity - enrolled_count`).",
						},
						{
							ID:              "les_sql_2_2",
							Title:           "CTEs (WITH) y funciones de ventana para informes claros",
							DurationMinutes: 26,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Dividir consultas complejas en pasos nombrados con `WITH`.\n- Utilizar `ROW_NUMBER()` para seleccionar la próxima edición activa de cada curso.\n- Calcular acumulados de facturación por mes.\n\n## Ejemplo con ROW_NUMBER()\n\n```sql\nWITH ranked AS (\n    SELECT *, ROW_NUMBER() OVER (PARTITION BY course_id ORDER BY start_date ASC) AS rn\n    FROM editions\n    WHERE status IN ('active', 'upcoming')\n)\nSELECT * FROM ranked WHERE rn = 1;\n```\n\n## Ejercicio práctico\n\nAdapta la consulta para incluir cursos que todavía no tienen ninguna edición planificada.",
						},
						{
							ID:              "les_sql_2_3",
							Title:           "UPSERT idempotente con ON CONFLICT DO UPDATE",
							DurationMinutes: 20,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Implementar contadores secuenciales atómicos (`legacy_invoice_seq`) y progreso de lecciones.\n- Evitar condiciones de carrera de tipo *check-then-insert*.\n- Usar `INSERT OR IGNORE` en seeders deterministas.\n\n## Ejemplo de UPSERT\n\n```sql\nINSERT INTO legacy_invoice_seq (year, last_seq) VALUES (2027, 1)\nON CONFLICT(year) DO UPDATE SET last_seq = last_seq + 1;\n```\n\n## Ejercicio práctico\n\nEscribe el `UPSERT` que marca una lección como completada o pendiente en `lesson_progress`.",
						},
					},
				},
				{
					ID:          "mod_sql_3",
					Title:       "Índices, planes de ejecución y transacciones seguras",
					Description: "EXPLAIN QUERY PLAN, índices selectivos y diagnóstico de consultas lentas.",
					OrderIndex:  3,
					Lessons: []seedLesson{
						{
							ID:              "les_sql_3_1",
							Title:           "Leer EXPLAIN QUERY PLAN para detectar escaneos completos",
							DurationMinutes: 25,
							OrderIndex:      1,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Interpretar `SCAN` frente a `SEARCH ... USING INDEX` en SQLite.\n- Diseñar índices que cubran filtros frecuentes como `orders(user_id)` o `notifications_outbox(created_at DESC)`.\n- Recordar que cada índice extra tiene un coste en escritura.\n\n## Inspección rápida\n\n```sql\nEXPLAIN QUERY PLAN\nSELECT * FROM orders WHERE user_id = 'usr_student_ana' ORDER BY created_at DESC;\n```\n\n## Ejercicio práctico\n\nCompara el plan de ejecución de una consulta filtrando por `status` con y sin índice.",
						},
						{
							ID:              "les_sql_3_2",
							Title:           "Transacciones atómicas y control de capacidad sin sobreventa",
							DurationMinutes: 28,
							OrderIndex:      2,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Actualizar `editions.enrolled_count` de forma condicional (`WHERE enrolled_count < capacity`).\n- Comprobar `RowsAffected()` para rechazar sobreventas de forma determinista.\n- Coordinar revocaciones de matrícula y liberación de plazas en reembolsos.\n\n## Actualización atómica\n\n```sql\nUPDATE editions\nSET enrolled_count = enrolled_count + 1\nWHERE id = ? AND enrolled_count < capacity;\n```\n\n## Ejercicio práctico\n\nAplica el mismo patrón condicional para limitar el número máximo de usos (`max_uses`) de un cupón.",
						},
						{
							ID:              "les_sql_3_3",
							Title:           "Auditoría de integridad y verificación de backups",
							DurationMinutes: 20,
							OrderIndex:      3,
							IsPreview:       0,
							ContentMarkdown: "## Objetivos de la lección\n\n- Ejecutar `PRAGMA integrity_check` y `PRAGMA foreign_key_check` periódicamente.\n- Construir consultas de reconciliación entre pedidos, cuotas pagadas y facturas emitidas.\n- Realizar copias consistentes de bases de datos SQLite en modo WAL.\n\n## Ejercicio práctico\n\nEscribe una consulta que detecte cualquier pedido cuyo `paid_cents` no coincida con la suma de sus cuotas en estado `paid` o `refunded`.",
						},
					},
				},
			},
		},
	}
}
