package repo

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"libapi/internal/model"
)

type MemHub struct {
	mu         sync.Mutex
	books      map[int]model.Book
	readers    map[int]model.Reader
	loans      map[int]model.Loan
	users      map[int]model.User
	nextBook   int
	nextReader int
	nextLoan   int
	nextUser   int
}

func NewMemHub() *MemHub {
	return &MemHub{
		books:   make(map[int]model.Book),
		readers: make(map[int]model.Reader),
		loans:   make(map[int]model.Loan),
		users:   make(map[int]model.User),
	}
}

func (m *MemHub) SetUserRole(email, role string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, u := range m.users {
		if strings.EqualFold(u.Email, email) {
			u.Role = role
			m.users[id] = u
		}
	}
}

func (m *MemHub) Books() BookStore     { return &memBooks{h: m, lock: true} }
func (m *MemHub) Readers() ReaderStore { return &memReaders{h: m, lock: true} }
func (m *MemHub) Loans() LoanStore     { return &memLoans{h: m, lock: true} }
func (m *MemHub) Users() UserStore     { return &memUsers{h: m} }

type memTxScope struct {
	h *MemHub
}

func (s *memTxScope) Books() BookStore     { return &memBooks{h: s.h} }
func (s *memTxScope) Readers() ReaderStore { return &memReaders{h: s.h} }
func (s *memTxScope) Loans() LoanStore     { return &memLoans{h: s.h} }

func copyMap[V any](src map[int]V) map[int]V {
	dst := make(map[int]V, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func (m *MemHub) WithinTx(ctx context.Context, fn func(TxScope) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	snapBooks := copyMap(m.books)
	snapReaders := copyMap(m.readers)
	snapLoans := copyMap(m.loans)
	nb, nr, nl := m.nextBook, m.nextReader, m.nextLoan

	if err := fn(&memTxScope{h: m}); err != nil {
		m.books = snapBooks
		m.readers = snapReaders
		m.loans = snapLoans
		m.nextBook, m.nextReader, m.nextLoan = nb, nr, nl
		return err
	}
	return nil
}

type memBooks struct {
	h    *MemHub
	lock bool
}

func (r *memBooks) guard() func() {
	if !r.lock {
		return func() {}
	}
	r.h.mu.Lock()
	return r.h.mu.Unlock
}

func (r *memBooks) All(ctx context.Context) ([]model.Book, error) {
	defer r.guard()()
	out := make([]model.Book, 0, len(r.h.books))
	for _, b := range r.h.books {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memBooks) ByID(ctx context.Context, id int) (*model.Book, error) {
	defer r.guard()()
	b, ok := r.h.books[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &b, nil
}

func (r *memBooks) LockByID(ctx context.Context, id int) (*model.Book, error) {
	return r.ByID(ctx, id)
}

func (r *memBooks) Insert(ctx context.Context, b model.Book) (*model.Book, error) {
	defer r.guard()()
	r.h.nextBook++
	b.ID = r.h.nextBook
	r.h.books[b.ID] = b
	return &b, nil
}

func (r *memBooks) Update(ctx context.Context, b model.Book) (*model.Book, error) {
	defer r.guard()()
	if _, ok := r.h.books[b.ID]; !ok {
		return nil, ErrNotFound
	}
	r.h.books[b.ID] = b
	return &b, nil
}

func (r *memBooks) AdjustCopies(ctx context.Context, id, delta int) error {
	defer r.guard()()
	b, ok := r.h.books[id]
	if !ok {
		return ErrNotFound
	}
	b.AvailableCopies += delta
	r.h.books[id] = b
	return nil
}

func (r *memBooks) Delete(ctx context.Context, id int) error {
	defer r.guard()()
	if _, ok := r.h.books[id]; !ok {
		return ErrNotFound
	}
	delete(r.h.books, id)
	return nil
}

func (r *memBooks) Search(ctx context.Context, f model.BookFilter) ([]model.Book, error) {
	defer r.guard()()
	has := func(src, part string) bool {
		return part == "" || strings.Contains(strings.ToLower(src), strings.ToLower(part))
	}
	out := make([]model.Book, 0)
	for _, b := range r.h.books {
		if !has(b.Title, f.Title) || !has(b.Author, f.Author) || !has(b.Genre, f.Genre) {
			continue
		}
		if f.Year != 0 && b.Year != f.Year {
			continue
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

type memReaders struct {
	h    *MemHub
	lock bool
}

func (r *memReaders) guard() func() {
	if !r.lock {
		return func() {}
	}
	r.h.mu.Lock()
	return r.h.mu.Unlock
}

func (r *memReaders) All(ctx context.Context, name string) ([]model.Reader, error) {
	defer r.guard()()
	out := make([]model.Reader, 0, len(r.h.readers))
	for _, rd := range r.h.readers {
		full := strings.ToLower(rd.FirstName + " " + rd.LastName)
		if name == "" || strings.Contains(full, strings.ToLower(name)) {
			out = append(out, rd)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memReaders) ByID(ctx context.Context, id int) (*model.Reader, error) {
	defer r.guard()()
	rd, ok := r.h.readers[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &rd, nil
}

func (r *memReaders) LockByID(ctx context.Context, id int) (*model.Reader, error) {
	return r.ByID(ctx, id)
}

func (r *memReaders) EmailTaken(ctx context.Context, email string, skipID int) (bool, error) {
	defer r.guard()()
	for _, rd := range r.h.readers {
		if rd.ID != skipID && strings.EqualFold(rd.Email, email) {
			return true, nil
		}
	}
	return false, nil
}

func (r *memReaders) Insert(ctx context.Context, rd model.Reader) (*model.Reader, error) {
	defer r.guard()()
	r.h.nextReader++
	rd.ID = r.h.nextReader
	r.h.readers[rd.ID] = rd
	return &rd, nil
}

func (r *memReaders) Update(ctx context.Context, rd model.Reader) (*model.Reader, error) {
	defer r.guard()()
	if _, ok := r.h.readers[rd.ID]; !ok {
		return nil, ErrNotFound
	}
	r.h.readers[rd.ID] = rd
	return &rd, nil
}

func (r *memReaders) Delete(ctx context.Context, id int) error {
	defer r.guard()()
	if _, ok := r.h.readers[id]; !ok {
		return ErrNotFound
	}
	delete(r.h.readers, id)
	return nil
}

type memLoans struct {
	h    *MemHub
	lock bool
}

func (r *memLoans) guard() func() {
	if !r.lock {
		return func() {}
	}
	r.h.mu.Lock()
	return r.h.mu.Unlock
}

func (r *memLoans) All(ctx context.Context) ([]model.Loan, error) {
	defer r.guard()()
	out := make([]model.Loan, 0, len(r.h.loans))
	for _, l := range r.h.loans {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memLoans) Active(ctx context.Context) ([]model.Loan, error) {
	defer r.guard()()
	out := make([]model.Loan, 0)
	for _, l := range r.h.loans {
		if !l.IsReturned {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memLoans) ByID(ctx context.Context, id int) (*model.Loan, error) {
	defer r.guard()()
	l, ok := r.h.loans[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &l, nil
}

func (r *memLoans) LockByID(ctx context.Context, id int) (*model.Loan, error) {
	return r.ByID(ctx, id)
}

func (r *memLoans) ByReader(ctx context.Context, readerID int) ([]model.Loan, error) {
	defer r.guard()()
	out := make([]model.Loan, 0)
	for _, l := range r.h.loans {
		if l.ReaderID == readerID {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memLoans) CountActiveBook(ctx context.Context, bookID int) (int, error) {
	defer r.guard()()
	n := 0
	for _, l := range r.h.loans {
		if l.BookID == bookID && !l.IsReturned {
			n++
		}
	}
	return n, nil
}

func (r *memLoans) CountActiveReader(ctx context.Context, readerID int) (int, error) {
	defer r.guard()()
	n := 0
	for _, l := range r.h.loans {
		if l.ReaderID == readerID && !l.IsReturned {
			n++
		}
	}
	return n, nil
}

func (r *memLoans) Insert(ctx context.Context, l model.Loan) (*model.Loan, error) {
	defer r.guard()()
	r.h.nextLoan++
	l.ID = r.h.nextLoan
	r.h.loans[l.ID] = l
	return &l, nil
}

func (r *memLoans) MarkReturned(ctx context.Context, id int, when time.Time) (*model.Loan, error) {
	defer r.guard()()
	l, ok := r.h.loans[id]
	if !ok {
		return nil, ErrNotFound
	}
	l.IsReturned = true
	l.ReturnedAt = &when
	r.h.loans[id] = l
	return &l, nil
}

func (r *memLoans) CollectStats(ctx context.Context) (RawStats, error) {
	defer r.guard()()
	var st RawStats
	st.TotalBooks = len(r.h.books)
	st.ReadersCount = len(r.h.readers)
	for _, b := range r.h.books {
		st.TotalCopies += b.TotalCopies
		st.AvailableCopies += b.AvailableCopies
	}
	now := time.Now()
	perBook := make(map[int]int)
	for _, l := range r.h.loans {
		perBook[l.BookID]++
		st.LoansByMonth[int(l.BorrowedAt.Month())-1]++
		if !l.IsReturned {
			st.ActiveLoans++
			if now.After(l.DueDate) {
				st.OverdueLoans++
			}
		}
	}
	st.TopBooks = make([]model.TopBook, 0, len(perBook))
	for id, cnt := range perBook {
		if b, ok := r.h.books[id]; ok {
			st.TopBooks = append(st.TopBooks, model.TopBook{BookID: id, Title: b.Title, LoanCount: cnt})
		}
	}
	sort.Slice(st.TopBooks, func(i, j int) bool {
		if st.TopBooks[i].LoanCount != st.TopBooks[j].LoanCount {
			return st.TopBooks[i].LoanCount > st.TopBooks[j].LoanCount
		}
		return st.TopBooks[i].BookID < st.TopBooks[j].BookID
	})
	if len(st.TopBooks) > 3 {
		st.TopBooks = st.TopBooks[:3]
	}
	return st, nil
}

type memUsers struct {
	h *MemHub
}

func (r *memUsers) ByID(ctx context.Context, id int) (*model.User, error) {
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	u, ok := r.h.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &u, nil
}

func (r *memUsers) ByEmail(ctx context.Context, email string) (*model.User, error) {
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	for _, u := range r.h.users {
		if strings.EqualFold(u.Email, email) {
			cp := u
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *memUsers) ByUsername(ctx context.Context, username string) (*model.User, error) {
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	for _, u := range r.h.users {
		if strings.EqualFold(u.Username, username) {
			cp := u
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *memUsers) EmailTaken(ctx context.Context, email string) (bool, error) {
	_, err := r.ByEmail(ctx, email)
	return err == nil, nil
}

func (r *memUsers) UsernameTaken(ctx context.Context, username string) (bool, error) {
	_, err := r.ByUsername(ctx, username)
	return err == nil, nil
}

func (r *memUsers) Insert(ctx context.Context, u model.User) (*model.User, error) {
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	r.h.nextUser++
	u.ID = r.h.nextUser
	u.CreatedAt = time.Now()
	r.h.users[u.ID] = u
	return &u, nil
}
