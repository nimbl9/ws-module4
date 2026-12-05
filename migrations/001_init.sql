CREATE TABLE IF NOT EXISTS books (
    id SERIAL PRIMARY KEY,
    title TEXT NOT NULL CHECK (char_length(btrim(title)) > 0),
    author TEXT NOT NULL CHECK (char_length(btrim(author)) > 0),
    year INT NOT NULL CHECK (year > 0),
    genre TEXT NOT NULL CHECK (char_length(btrim(genre)) > 0),
    total_copies INT NOT NULL CHECK (total_copies >= 1),
    available_copies INT NOT NULL CHECK (available_copies >= 0 AND available_copies <= total_copies)
);

CREATE TABLE IF NOT EXISTS readers (
    id SERIAL PRIMARY KEY,
    first_name TEXT NOT NULL CHECK (char_length(btrim(first_name)) > 0),
    last_name TEXT NOT NULL CHECK (char_length(btrim(last_name)) > 0),
    email TEXT NOT NULL UNIQUE CHECK (char_length(btrim(email)) > 3),
    age INT NOT NULL CHECK (age >= 1 AND age <= 120),
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS loans (
    id SERIAL PRIMARY KEY,
    book_id INT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    reader_id INT NOT NULL REFERENCES readers(id) ON DELETE CASCADE,
    borrowed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    due_date TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ NULL,
    is_returned BOOLEAN NOT NULL DEFAULT FALSE,
    CHECK (due_date >= borrowed_at),
    CHECK ((is_returned = FALSE AND returned_at IS NULL) OR (is_returned = TRUE AND returned_at IS NOT NULL))
);

CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    username TEXT NOT NULL UNIQUE CHECK (char_length(btrim(username)) >= 3),
    email TEXT NOT NULL UNIQUE CHECK (char_length(btrim(email)) > 3),
    password_hash TEXT NOT NULL CHECK (char_length(password_hash) > 0),
    role TEXT NOT NULL DEFAULT 'USER' CHECK (role IN ('USER', 'ADMIN')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_loans_book_active ON loans (book_id) WHERE is_returned = FALSE;
CREATE INDEX IF NOT EXISTS idx_loans_reader_active ON loans (reader_id) WHERE is_returned = FALSE;
CREATE INDEX IF NOT EXISTS idx_books_author ON books (LOWER(author));
CREATE INDEX IF NOT EXISTS idx_books_genre ON books (LOWER(genre));
