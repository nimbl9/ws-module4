package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"libapi/internal/cfg"
	"libapi/internal/db"
	"libapi/internal/model"
	"libapi/internal/repo"
	"libapi/internal/service"
)

func openTestPG(t *testing.T) (*sql.DB, string) {
	t.Helper()
	cfg.LoadFile(filepath.Join("..", "..", ".env"))
	conf := cfg.Read()

	schema := fmt.Sprintf("libapi_test_%d", time.Now().UnixNano())
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(conf.DBUser, conf.DBPass),
		Host:   fmt.Sprintf("%s:%s", conf.DBHost, conf.DBPort),
		Path:   conf.DBName,
	}
	q := u.Query()
	q.Set("sslmode", conf.DBSSLMode)
	u.RawQuery = q.Encode()

	adminPool, err := db.Connect(u.String())
	if err == nil && db.Check(context.Background(), adminPool) != nil {
		_ = adminPool.Close()
		u.Path = "postgres"
		adminPool, err = db.Connect(u.String())
	}
	if err != nil {
		t.Skipf("пропуск интеграционного теста postgres: %v", err)
	}
	if err := db.Check(context.Background(), adminPool); err != nil {
		_ = adminPool.Close()
		t.Skipf("пропуск интеграционного теста postgres (укажите DB_PASSWORD в .env): %v", err)
	}

	if _, err := adminPool.Exec(`CREATE SCHEMA ` + schema); err != nil {
		_ = adminPool.Close()
		t.Fatalf("не вышло создать тестовую схему: %v", err)
	}

	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	dsn := u.String()

	pool, err := db.Connect(dsn)
	if err != nil {
		_ = adminPool.Close()
		t.Fatalf("не вышло открыть пул со схемой: %v", err)
	}

	ddl, err := os.ReadFile(filepath.Join("..", "..", "migrations", "001_init.sql"))
	if err != nil {
		t.Fatalf("не найден 001_init.sql: %v", err)
	}
	if _, err := pool.Exec(string(ddl)); err != nil {
		t.Fatalf("ошибка миграции 001_init.sql: %v", err)
	}

	t.Cleanup(func() {
		_ = pool.Close()
		_, _ = adminPool.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
		_ = adminPool.Close()
	})
	return pool, dsn
}

func TestPGBooksAndReadersCRUDWithSQLInjectionCheck(t *testing.T) {
	pool, _ := openTestPG(t)
	ctx := context.Background()

	books := repo.NewBookRepo(pool)
	readers := repo.NewReaderRepo(pool)

	saved, err := books.Insert(ctx, model.Book{
		Title:           "Абай жолы",
		Author:          "Мухтар Ауэзов",
		Year:            1942,
		Genre:           "роман",
		TotalCopies:     3,
		AvailableCopies: 3,
	})
	if err != nil {
		t.Fatalf("insert book: %v", err)
	}

	payload := `' OR '1'='1'; DROP TABLE books;`
	found, err := books.Search(ctx, model.BookFilter{Author: payload})
	if err != nil {
		t.Fatalf("поиск с инъекцией вернул ошибку: %v", err)
	}
	if len(found) != 0 {
		t.Fatalf("инъекция не должна находить книги, найдено %d", len(found))
	}

	stillHere, err := books.ByID(ctx, saved.ID)
	if err != nil || stillHere.Title != "Абай жолы" {
		t.Fatalf("таблица книг пострадала или запись пропала: %v", err)
	}

	rd, err := readers.Insert(ctx, model.Reader{
		FirstName: "Алихан",
		LastName:  "Серикбаев",
		Email:     "alikhan@pg.kz",
		Age:       21,
		IsActive:  true,
	})
	if err != nil || rd.ID <= 0 {
		t.Fatalf("insert reader: %v", err)
	}
}

func TestPGUsersAndStatsPersistence(t *testing.T) {
	pool, dsn := openTestPG(t)
	ctx := context.Background()

	users := repo.NewUserRepo(pool)
	books := repo.NewBookRepo(pool)
	readers := repo.NewReaderRepo(pool)
	loans := repo.NewLoanRepo(pool)

	u, err := users.Insert(ctx, model.User{
		Username:     "dina",
		Email:        "dina@pg.kz",
		PasswordHash: "hashed-secret",
		Role:         model.RoleUser,
	})
	if err != nil || u.ID <= 0 {
		t.Fatalf("insert user: %v", err)
	}

	b, _ := books.Insert(ctx, model.Book{Title: "Кочевники", Author: "Ильяс Есенберлин", Year: 1976, Genre: "история", TotalCopies: 4, AvailableCopies: 3})
	r, _ := readers.Insert(ctx, model.Reader{FirstName: "Дина", LastName: "Нурланова", Email: "dina@reader.kz", Age: 20, IsActive: true})
	now := time.Now()
	_, err = loans.Insert(ctx, model.Loan{BookID: b.ID, ReaderID: r.ID, BorrowedAt: now, DueDate: now.AddDate(0, 0, 14)})
	if err != nil {
		t.Fatalf("insert loan: %v", err)
	}

	reopened, err := db.Connect(dsn)
	if err != nil {
		t.Fatalf("reopen pool: %v", err)
	}
	defer reopened.Close()

	st, err := repo.NewLoanRepo(reopened).CollectStats(ctx)
	if err != nil {
		t.Fatalf("collect stats: %v", err)
	}
	if st.TotalBooks != 1 || st.TotalCopies != 4 || st.AvailableCopies != 3 || st.ActiveLoans != 1 {
		t.Fatalf("неверная статистика после переподключения: %+v", st)
	}
}

func TestPGTransactionRollbackOnFailedLoan(t *testing.T) {
	pool, _ := openTestPG(t)
	ctx := context.Background()

	books := repo.NewBookRepo(pool)
	readers := repo.NewReaderRepo(pool)
	loans := repo.NewLoanRepo(pool)
	tx := repo.NewTxBox(pool)
	loanSvc := service.NewLoanSvc(loans, readers, tx)

	b, _ := books.Insert(ctx, model.Book{Title: "Чистый код", Author: "Robert Martin", Year: 2008, Genre: "IT", TotalCopies: 2, AvailableCopies: 2})
	inactive, _ := readers.Insert(ctx, model.Reader{FirstName: "Аружан", LastName: "Касымова", Email: "aruzhan@pg.kz", Age: 25, IsActive: false})

	if _, err := loanSvc.Issue(ctx, model.LoanIn{BookID: b.ID, ReaderID: inactive.ID}); err == nil {
		t.Fatal("ожидали отказ выдачи неактивному читателю")
	}

	after, err := books.ByID(ctx, b.ID)
	if err != nil {
		t.Fatalf("не удалось перечитать книгу: %v", err)
	}
	if after.AvailableCopies != 2 {
		t.Fatalf("ROLLBACK не сработал: ожидали 2 экземпляра, стало %d", after.AvailableCopies)
	}
	allLoans, _ := loans.All(ctx)
	if len(allLoans) != 0 {
		t.Fatalf("после ROLLBACK не должно быть записей о выдаче, их %d", len(allLoans))
	}
}

func TestPGConcurrentLastCopyLoan(t *testing.T) {
	pool, _ := openTestPG(t)
	ctx := context.Background()

	books := repo.NewBookRepo(pool)
	readers := repo.NewReaderRepo(pool)
	loans := repo.NewLoanRepo(pool)
	tx := repo.NewTxBox(pool)
	loanSvc := service.NewLoanSvc(loans, readers, tx)

	lastBook, _ := books.Insert(ctx, model.Book{Title: "Единственный том", Author: "Абай Кунанбаев", Year: 1904, Genre: "поэзия", TotalCopies: 1, AvailableCopies: 1})

	const workers = 10
	readerIDs := make([]int, workers)
	for i := 0; i < workers; i++ {
		rd, err := readers.Insert(ctx, model.Reader{
			FirstName: fmt.Sprintf("Ерсултан%d", i),
			LastName:  "Жумабеков",
			Email:     fmt.Sprintf("yersultan%d@pg.kz", i),
			Age:       24,
			IsActive:  true,
		})
		if err != nil {
			t.Fatalf("insert reader: %v", err)
		}
		readerIDs[i] = rd.ID
	}

	var okCnt, clashCnt int32
	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)
		rid := readerIDs[i]
		go func() {
			defer wg.Done()
			<-start
			_, err := loanSvc.Issue(ctx, model.LoanIn{BookID: lastBook.ID, ReaderID: rid})
			if err == nil {
				atomic.AddInt32(&okCnt, 1)
				return
			}
			var f *service.Fault
			if errors.As(err, &f) && f.Code == "BOOK_NOT_AVAILABLE" {
				atomic.AddInt32(&clashCnt, 1)
			}
		}()
	}

	close(start)
	wg.Wait()

	if okCnt != 1 || clashCnt != workers-1 {
		t.Fatalf("конкурентная выдача: успешных=%d (ждали 1), отказов=%d (ждали %d)", okCnt, clashCnt, workers-1)
	}

	updatedBook, _ := books.ByID(ctx, lastBook.ID)
	if updatedBook.AvailableCopies != 0 {
		t.Fatalf("остаток должен быть 0, а он %d", updatedBook.AvailableCopies)
	}
}
