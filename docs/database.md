# Database

The initial schema is in `apps/api/internal/database/migrations/001_initial.sql` and is applied with Goose at API startup. It defines users/roles, classes and enrollments, subjects and question banks, typed questions and options, exam configuration and assignments, attempts and persisted ordering, answers, activity logs, grading records, audit logs, sessions, and settings.

ERD highlights: users have many roles through `user_roles`; students join classes through `class_students`; banks contain questions; exams select questions through `exam_questions` and participants through `exam_assignments`; attempts own ordered `attempt_questions`, answers, activity records, and grades. Attempt uniqueness is enforced by both an attempt-number constraint and a partial unique index for active attempts.

```mermaid
erDiagram
    USERS ||--o{ USER_ROLES : has
    ROLES ||--o{ USER_ROLES : grants
    USERS ||--o{ CLASS_STUDENTS : enrolls
    CLASSES ||--o{ CLASS_STUDENTS : contains
    SUBJECTS ||--o{ QUESTION_BANKS : groups
    USERS ||--o{ QUESTION_BANKS : owns
    QUESTION_BANKS ||--o{ QUESTIONS : contains
    QUESTIONS ||--o{ QUESTION_OPTIONS : offers
    SUBJECTS ||--o{ EXAMS : covers
    USERS ||--o{ EXAMS : creates
    EXAMS ||--o{ EXAM_QUESTIONS : selects
    QUESTIONS ||--o{ EXAM_QUESTIONS : appears
    EXAMS ||--o{ EXAM_ASSIGNMENTS : assigns
    USERS ||--o{ EXAM_ASSIGNMENTS : takes
    EXAMS ||--o{ EXAM_ATTEMPTS : starts
    USERS ||--o{ EXAM_ATTEMPTS : owns
    EXAM_ATTEMPTS ||--o{ ATTEMPT_QUESTIONS : snapshots
    QUESTIONS ||--o{ ATTEMPT_QUESTIONS : snapshots
    EXAM_ATTEMPTS ||--o{ STUDENT_ANSWERS : saves
    QUESTIONS ||--o{ STUDENT_ANSWERS : answers
    EXAM_ATTEMPTS ||--o{ EXAM_ACTIVITY_LOGS : records
    EXAM_ATTEMPTS ||--o{ GRADING_RECORDS : grades
    USERS ||--o{ SESSIONS : authenticates
```

JSONB content fields allow rich text payload evolution. Correctness lives in private question option records and must never be returned by student attempt endpoints. Migration rollback drops the application schema objects.
