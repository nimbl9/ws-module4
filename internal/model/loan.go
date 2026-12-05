package model

import "time"

type Loan struct {
	ID         int        `json:"id"`
	BookID     int        `json:"bookId"`
	ReaderID   int        `json:"readerId"`
	BorrowedAt time.Time  `json:"borrowedAt"`
	DueDate    time.Time  `json:"dueDate"`
	ReturnedAt *time.Time `json:"returnedAt"`
	IsReturned bool       `json:"isReturned"`
}

type LoanIn struct {
	BookID   int `json:"bookId"`
	ReaderID int `json:"readerId"`
	DueDays  int `json:"dueDays"`
}

type TopBook struct {
	BookID    int    `json:"bookId"`
	Title     string `json:"title"`
	LoanCount int    `json:"loanCount"`
}

type Stats struct {
	TotalBooks          int       `json:"totalBooks"`
	TotalCopies         int       `json:"totalCopies"`
	AvailableCopies     int       `json:"availableCopies"`
	AvailabilityPercent float64   `json:"availabilityPercent"`
	ReadersCount        int       `json:"readersCount"`
	ActiveLoans         int       `json:"activeLoans"`
	OverdueLoans        int       `json:"overdueLoans"`
	TopBooks            []TopBook `json:"topBooks"`
	LoansByMonth        [12]int   `json:"loansByMonth"`
}
