# CSV imports

Both endpoints accept a raw comma-separated UTF-8 file with an exact header. Standard CSV quoting, CRLF, LF and a UTF-8 BOM are supported. Send `Content-Type: text/csv; charset=utf-8`, the session cookie and `X-CSRF-Token`. The request body limit is 256 KiB. Add `?dry_run=true` to validate without writing.

A valid dry run returns `200` and `data.validated`. A completed import returns `201` and `data.imported`. Row validation errors return `422` with an `errors` array containing the one-based physical starting line and a message for each rejected record. Structural file errors return `400`. Concurrent username or email conflicts during a student import return `409` with the affected line. Batches are atomic. Every committed record has an audit entry carrying the operator and record ID.

## Students

`POST /api/v1/users/import.csv` requires an admin or super admin. Each request may contain up to 25 students.

```csv
username,full_name,email,password
student-001,"Siswa, Contoh",student-001@example.test,Replace-with-a-unique-password
```

The role is always `student`. Usernames follow normal account validation and compare case-insensitively. Email is optional and duplicate checking follows the database’s exact-match email constraint. Passwords are required, 12 to 1024 bytes, and hashed with Argon2id on commit. CSV responses and audit logs omit passwords. Treat real enrollment files as credentials, distribute passwords through an approved secure channel, and remove working copies under the school’s retention policy.

## Questions

`POST /api/v1/question-banks/{id}/questions/import.csv` requires an admin or the teacher who owns the bank. Each request may contain up to 100 questions.

```csv
question_type,prompt,difficulty,points,option_a,option_b,option_c,option_d,correct_option
single_choice,What is 2 plus 2?,easy,2,3,4,5,,B
essay,Explain your reasoning.,medium,5,,,,,
```

Types are `single_choice` and `essay`. Difficulties are `easy`, `medium`, and `hard`. Points must be greater than zero and at most 10000, with up to two decimal places. Prompts are limited to 4000 bytes, and options to 1000 bytes each. A single-choice row requires two to four distinct options and exactly one correct letter in A through D, pointing to a filled column. Leave all option fields blank for essays. The exact trimmed prompt and type must be unique within the file and among existing questions in the selected bank. Importing adds records to the bank and leaves existing exams and results intact.
