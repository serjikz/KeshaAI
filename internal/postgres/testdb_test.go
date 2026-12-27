//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"net/url"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func startTestPostgres(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	// Docker назначает свободный порт, а учётные данные создаются только для этого контейнера.
	container, err := tcpostgres.Run(ctx, "postgres:17",
		tcpostgres.WithDatabase("kesha_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword(rand.Text()),
		tcpostgres.BasicWaitStrategies(),
	)
	// Регистрируем очистку до проверки ошибки: контейнер мог частично запуститься.
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("запуск тестового PostgreSQL: %v", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("получение адреса тестового PostgreSQL: %v", err)
	}
	return dsn
}

func applyTestMigrations(ctx context.Context, t *testing.T, dsn string) {
	t.Helper()
	// Go запускает тест из каталога пакета internal/postgres.
	migrationsDir := filepath.Join("..", "..", "migrations")
	cmd := exec.CommandContext(ctx, "goose", "-env=none", "-dir", migrationsDir, "-table", "goose_db_version", "up")
	// Передаём DSN только процессу Goose, не меняя окружение самого теста.
	cmd.Env = append(cmd.Environ(), "GOOSE_DRIVER=postgres", "GOOSE_DBSTRING="+dsn)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("применение миграций Goose: %v\n%s", err, output)
	}
	t.Logf("Goose:\n%s", output)
}

func createTestAppPool(ctx context.Context, t *testing.T, admin *pgx.Conn, dsn string) *pgxpool.Pool {
	t.Helper()
	password := rand.Text()
	// CREATE ROLE не принимает параметры. PostgreSQL сам экранирует строковый литерал через %L.
	var createRoleSQL string
	err := admin.QueryRow(ctx, "SELECT format('CREATE ROLE kesha_app LOGIN PASSWORD %L', $1::text)", password).Scan(&createRoleSQL)
	if err != nil {
		t.Fatalf("подготовка SQL для создания роли: %v", err)
	}
	if _, err := admin.Exec(ctx, createRoleSQL); err != nil {
		t.Fatalf("создание тестовой роли kesha_app: %v", err)
	}
	if _, err := admin.Exec(ctx, `
		GRANT CONNECT ON DATABASE kesha_test TO kesha_app;
		GRANT USAGE ON SCHEMA public TO kesha_app;
		GRANT SELECT, INSERT ON TABLE public.users, public.conversations, public.messages TO kesha_app;
	`); err != nil {
		t.Fatalf("настройка прав тестовой роли: %v", err)
	}

	// Используем тот же адрес контейнера, заменяя только учётные данные.
	appURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("не удалось разобрать адрес тестового PostgreSQL")
	}
	appURL.User = url.User("kesha_app")
	pool, err := NewPool(ctx, appURL.String(), password)
	if err != nil {
		t.Fatalf("подключение под тестовой ролью kesha_app: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func checkTestAppPrivileges(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var database, role string
	if err := pool.QueryRow(ctx, "SELECT current_database(), current_user").Scan(&database, &role); err != nil {
		t.Fatal(err)
	}
	if database != "kesha_test" || role != "kesha_app" {
		t.Fatal("тест требует отдельную БД kesha_test и роль kesha_app")
	}

	var databasePrivilegesOK bool
	err := pool.QueryRow(ctx, `
		SELECT has_database_privilege(current_database(), 'CONNECT')
		   AND has_schema_privilege('public', 'USAGE')
		   AND NOT has_database_privilege(current_database(), 'CREATE')
		   AND NOT has_schema_privilege('public', 'CREATE')`).Scan(&databasePrivilegesOK)
	if err != nil || !databasePrivilegesOK {
		t.Fatalf("неожиданные права на БД или схему, ошибка=%v", err)
	}

	for _, table := range []string{"public.users", "public.conversations", "public.messages"} {
		var canRead, canInsert, excessivePrivileges bool
		err := pool.QueryRow(ctx, `
			SELECT has_table_privilege($1, 'SELECT'),
			       has_table_privilege($1, 'INSERT'),
			       has_table_privilege($1, 'UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER, MAINTAIN, SELECT WITH GRANT OPTION, INSERT WITH GRANT OPTION')`, table).Scan(&canRead, &canInsert, &excessivePrivileges)
		if err != nil || !canRead || !canInsert || excessivePrivileges {
			t.Fatalf("неожиданные права на %s: SELECT=%t, INSERT=%t, лишние права=%t, ошибка=%v", table, canRead, canInsert, excessivePrivileges, err)
		}
	}

	var canAccessMigrations bool
	err = pool.QueryRow(ctx, `
		SELECT has_table_privilege('public.goose_db_version', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER, MAINTAIN')`).Scan(&canAccessMigrations)
	if err != nil || canAccessMigrations {
		t.Fatalf("неожиданные права на goose_db_version, ошибка=%v", err)
	}
	t.Log("роль kesha_app подключена, права на прикладные таблицы и миграции проверены")
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("подключение к тестовому PostgreSQL: %v", err)
	}
	t.Cleanup(func() {
		// Очистка выполняется после отмены контекста теста, поэтому создаём новый.
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		if err := conn.Close(closeCtx); err != nil {
			t.Errorf("закрытие соединения: %v", err)
		}
	})

	var database, role string
	var version int
	err = conn.QueryRow(ctx, "SELECT current_database(), current_user, current_setting('server_version_num')::int").Scan(&database, &role, &version)
	if err != nil {
		t.Fatal(err)
	}
	if database != "kesha_test" || role != "postgres" || version/10000 != 17 {
		t.Fatalf("неожиданный экземпляр PostgreSQL: БД=%s, роль=%s, версия=%d", database, role, version)
	}
	t.Logf("PostgreSQL %d, БД=%s, порт=%d", version, database, conn.Config().Port)

	// Применяем миграции только после проверки фактической БД и роли.
	applyTestMigrations(ctx, t, dsn)

	var tableCount int
	err = conn.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
		AND table_name IN ('users', 'conversations', 'messages', 'goose_db_version')`).Scan(&tableCount)
	if err != nil || tableCount != 4 {
		t.Fatalf("ожидались четыре таблицы после миграций, получено %d, ошибка=%v", tableCount, err)
	}

	var applied bool
	err = conn.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public.goose_db_version WHERE version_id = 1 AND is_applied)`).Scan(&applied)
	if err != nil || !applied {
		t.Fatalf("миграция 00001 не подтверждена, ошибка=%v", err)
	}
	t.Log("таблицы созданы, миграция 00001 зарегистрирована")

	pool := createTestAppPool(ctx, t, conn, dsn)
	checkTestAppPrivileges(ctx, t, pool)
	return pool
}
