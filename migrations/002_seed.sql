INSERT INTO books (title, author, year, genre, total_copies, available_copies)
VALUES
    ('Чистый код', 'Robert Martin', 2008, 'IT', 3, 3),
    ('Чистая архитектура', 'Robert Martin', 2017, 'IT', 2, 2),
    ('Абай жолы', 'Мухтар Ауэзов', 1942, 'роман', 4, 4),
    ('Кочевники', 'Ильяс Есенберлин', 1976, 'история', 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO readers (first_name, last_name, email, age, is_active)
VALUES
    ('Алихан', 'Серикбаев', 'alikhan@mail.kz', 21, TRUE),
    ('Дина', 'Нурланова', 'dina@mail.kz', 19, TRUE),
    ('Ерсултан', 'Жумабеков', 'yersultan@mail.kz', 34, TRUE),
    ('Аружан', 'Касымова', 'aruzhan@mail.kz', 27, FALSE)
ON CONFLICT (email) DO NOTHING;
